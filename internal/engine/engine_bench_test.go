package engine

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// benchHarness wires up the engine for benchmarking. It mirrors
// testHarness but takes a *testing.B and lives in the same package.
type benchHarness struct {
	accounts *account.Manager
	insts    *InMemoryInstruments
	engine   *Engine
	ctx      context.Context
	cancel   context.CancelFunc
}

func newBenchHarness(b *testing.B) *benchHarness {
	b.Helper()
	h := &benchHarness{
		accounts: account.NewManager(),
		insts:    NewInMemoryInstruments(),
	}
	h.insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	clk := NewFixedClock(time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC), time.Microsecond)
	idgen := NewSequentialIDGen("ord", "trd")
	h.engine = New(h.accounts, h.insts,
		WithClock(clk),
		WithIDGen(idgen),
		WithCommandBuffer(1024),
		WithEventBuffer(4096),
	)
	ctx, cancel := context.WithCancel(context.Background())
	h.ctx = ctx
	h.cancel = cancel
	go func() { _ = h.engine.Run(ctx) }()
	// Drain events so the matcher never blocks on a full buffer.
	go func() {
		for range h.engine.Events() {
		}
	}()
	b.Cleanup(func() { cancel() })
	return h
}

func mustAmountB(b *testing.B, s string) money.Amount {
	b.Helper()
	a, err := money.Parse(s)
	if err != nil {
		b.Fatalf("parse %q: %v", s, err)
	}
	return a
}

// BenchmarkPlaceOrder_NoMatch measures the hot path when every order
// simply rests in the book (no crossing liquidity). This isolates the
// cost of reserve + book insert, which is the typical steady-state
// write path for a maker-heavy market.
func BenchmarkPlaceOrder_NoMatch(b *testing.B) {
	h := newBenchHarness(b)
	// Give the maker account enough quote to reserve b.N buys of
	// 1 BTC @ descending prices; a single 10^12 credit is plenty.
	maker := domain.AccountID("maker")
	if err := h.accounts.Credit(maker, assetBRL, mustAmountB(b, "10000000")); err != nil {
		b.Fatal(err)
	}
	qty := mustAmountB(b, "0.00000001") // 1 satoshi: smallest possible
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		// Each order at a unique price so they all rest without
		// crossing. Price scales down to avoid overlap with any
		// opposite-side order (there are none, but keeping prices
		// distinct makes the bench comparable if we add asks later).
		price := money.FromRaw(int64(1_0000_0000 + i))
		if _, err := h.engine.PlaceOrder(h.ctx, maker, symbolBTCBRL, domain.SideBuy, price, qty, domain.TimeInForceGTC); err != nil {
			b.Fatalf("place: %v", err)
		}
	}
}

// BenchmarkPlaceOrder_FullMatch pre-populates the book with N asks and
// then fires N fully-crossing buys. Each buy fully fills against a
// single maker, isolating the cost of a single-fill match path.
func BenchmarkPlaceOrder_FullMatch(b *testing.B) {
	h := newBenchHarness(b)

	maker := domain.AccountID("maker")
	taker := domain.AccountID("taker")
	// Give the seller enough BTC to post b.N asks of 1 satoshi.
	if err := h.accounts.Credit(maker, assetBTC, mustAmountB(b, "1000000")); err != nil {
		b.Fatal(err)
	}
	// Give the buyer enough BRL to sweep them all at 1 BRL per
	// satoshi.
	if err := h.accounts.Credit(taker, assetBRL, mustAmountB(b, "10000000")); err != nil {
		b.Fatal(err)
	}

	qty := mustAmountB(b, "0.00000001")
	askPrice := mustAmountB(b, "1")

	// Seed b.N resting asks at the same price (price-time priority
	// keeps them distinct inside the level).
	for i := 0; i < b.N; i++ {
		if _, err := h.engine.PlaceOrder(h.ctx, maker, symbolBTCBRL, domain.SideSell, askPrice, qty, domain.TimeInForceGTC); err != nil {
			b.Fatalf("seed ask %d: %v", i, err)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := h.engine.PlaceOrder(h.ctx, taker, symbolBTCBRL, domain.SideBuy, askPrice, qty, domain.TimeInForceGTC); err != nil {
			b.Fatalf("take %d: %v", i, err)
		}
	}
}

// BenchmarkPlaceOrder_Partial exercises the partial-fill path: a single
// large maker sits on the book and a stream of small takers nibble at
// it. This measures the amortised cost of a match that does NOT remove
// the resting order.
func BenchmarkPlaceOrder_Partial(b *testing.B) {
	h := newBenchHarness(b)

	maker := domain.AccountID("maker")
	taker := domain.AccountID("taker")

	// Size the resting sell to cover every taker satoshi plus slack.
	makerQty := money.FromRaw(int64(b.N) + 1_000_000)
	if err := h.accounts.Credit(maker, assetBTC, makerQty); err != nil {
		b.Fatal(err)
	}
	if err := h.accounts.Credit(taker, assetBRL, mustAmountB(b, "10000000")); err != nil {
		b.Fatal(err)
	}

	askPrice := mustAmountB(b, "1")
	if _, err := h.engine.PlaceOrder(h.ctx, maker, symbolBTCBRL, domain.SideSell, askPrice, makerQty, domain.TimeInForceGTC); err != nil {
		b.Fatalf("seed maker: %v", err)
	}

	takerQty := mustAmountB(b, "0.00000001")
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := h.engine.PlaceOrder(h.ctx, taker, symbolBTCBRL, domain.SideBuy, askPrice, takerQty, domain.TimeInForceGTC); err != nil {
			b.Fatalf("nibble %d: %v", i, err)
		}
	}
}

// BenchmarkCancel measures engine-level cancel latency on a book that
// already holds b.N resting orders. This includes the cross-instrument
// scan that engine.handleCancel performs (single instrument here, so
// the scan is a single map lookup).
func BenchmarkCancel(b *testing.B) {
	h := newBenchHarness(b)

	maker := domain.AccountID("maker")
	if err := h.accounts.Credit(maker, assetBRL, mustAmountB(b, "10000000")); err != nil {
		b.Fatal(err)
	}
	qty := mustAmountB(b, "0.00000001")

	ids := make([]domain.OrderID, b.N)
	for i := 0; i < b.N; i++ {
		price := money.FromRaw(int64(1_0000_0000 + i))
		res, err := h.engine.PlaceOrder(h.ctx, maker, symbolBTCBRL, domain.SideBuy, price, qty, domain.TimeInForceGTC)
		if err != nil {
			b.Fatalf("seed %d: %v", i, err)
		}
		ids[i] = res.OrderID
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := h.engine.CancelOrder(h.ctx, ids[i]); err != nil {
			b.Fatalf("cancel %d: %v", i, err)
		}
	}
}

// BenchmarkBookSnapshot measures depth=10 snapshot cost against a book
// populated with 1000 resting price levels. The sort inside Snapshot is
// the dominant cost; this is a regression gauge, not a microbench.
func BenchmarkBookSnapshot(b *testing.B) {
	h := newBenchHarness(b)

	maker := domain.AccountID("maker")
	if err := h.accounts.Credit(maker, assetBRL, mustAmountB(b, "10000000")); err != nil {
		b.Fatal(err)
	}
	qty := mustAmountB(b, "0.00000001")
	const levels = 1000
	for i := 0; i < levels; i++ {
		price := money.FromRaw(int64(1_0000_0000 + i))
		if _, err := h.engine.PlaceOrder(h.ctx, maker, symbolBTCBRL, domain.SideBuy, price, qty, domain.TimeInForceGTC); err != nil {
			b.Fatalf("seed %d: %v", i, err)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 10); err != nil {
			b.Fatalf("snapshot: %v", err)
		}
	}
	_ = fmt.Sprintf
}
