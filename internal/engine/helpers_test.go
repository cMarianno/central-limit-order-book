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

// Test helpers. Keep them terse: the matching engine suite is large
// and every saved character in setup boilerplate pays off in
// readability across dozens of cases.

const (
	symbolBTCBRL domain.Symbol = "BTC/BRL"
	assetBTC     domain.Asset  = "BTC"
	assetBRL     domain.Asset  = "BRL"
)

// testHarness wires up every injectable the engine needs with
// deterministic defaults.
type testHarness struct {
	t         *testing.T
	accounts  *account.Manager
	insts     *InMemoryInstruments
	clock     *FixedClock
	idgen     *SequentialIDGen
	engine    *Engine
	cancelCtx context.CancelFunc
	ctx       context.Context
	events    <-chan Event
}

func newTestHarness(t *testing.T, opts ...Option) *testHarness {
	t.Helper()
	h := &testHarness{
		t:        t,
		accounts: account.NewManager(),
		insts:    NewInMemoryInstruments(),
		clock:    NewFixedClock(time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC), time.Second),
		idgen:    NewSequentialIDGen("ord", "trd"),
	}
	h.insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)

	baseOpts := []Option{
		WithClock(h.clock),
		WithIDGen(h.idgen),
		WithCommandBuffer(16),
		WithEventBuffer(64),
	}
	h.engine = New(h.accounts, h.insts, append(baseOpts, opts...)...)
	h.events = h.engine.Events()

	ctx, cancel := context.WithCancel(context.Background())
	h.ctx = ctx
	h.cancelCtx = cancel

	// Launch the actor in the background. Tests that need to assert
	// on clean shutdown call h.shutdown() explicitly.
	go func() {
		_ = h.engine.Run(ctx)
	}()

	t.Cleanup(func() {
		cancel()
		// Drain events so Run can close; a reasonable bound avoids
		// hanging if the engine did not close the channel for some
		// reason.
		deadline := time.After(500 * time.Millisecond)
		for {
			select {
			case _, ok := <-h.events:
				if !ok {
					return
				}
			case <-deadline:
				return
			}
		}
	})

	return h
}

// mustCredit credits (acc, asset, amt) directly via the ledger,
// bypassing the actor for setup convenience. Using the engine Credit
// here would be fine but would interleave setup events with test
// assertions.
func (h *testHarness) mustCredit(acc domain.AccountID, asset domain.Asset, raw string) {
	h.t.Helper()
	amt, err := money.Parse(raw)
	if err != nil {
		h.t.Fatalf("parse amount %q: %v", raw, err)
	}
	if err := h.accounts.Credit(acc, asset, amt); err != nil {
		h.t.Fatalf("credit %s %s=%s: %v", acc, asset, raw, err)
	}
}

func (h *testHarness) place(
	acc domain.AccountID,
	side domain.Side,
	priceRaw, qtyRaw string,
	tif domain.TimeInForce,
) PlaceResult {
	h.t.Helper()
	return h.placeOn(symbolBTCBRL, acc, side, priceRaw, qtyRaw, tif)
}

func (h *testHarness) placeOn(
	sym domain.Symbol,
	acc domain.AccountID,
	side domain.Side,
	priceRaw, qtyRaw string,
	tif domain.TimeInForce,
) PlaceResult {
	h.t.Helper()
	price, err := money.Parse(priceRaw)
	if err != nil {
		h.t.Fatalf("parse price %q: %v", priceRaw, err)
	}
	qty, err := money.Parse(qtyRaw)
	if err != nil {
		h.t.Fatalf("parse qty %q: %v", qtyRaw, err)
	}
	res, _ := h.engine.PlaceOrder(h.ctx, acc, sym, side, price, qty, tif)
	return res
}

func (h *testHarness) cancel(id domain.OrderID) CancelResult {
	h.t.Helper()
	res, _ := h.engine.CancelOrder(h.ctx, id)
	return res
}

func (h *testHarness) balance(acc domain.AccountID, asset domain.Asset) account.Balance {
	h.t.Helper()
	b, err := h.engine.Balance(h.ctx, acc)
	if err != nil {
		h.t.Fatalf("balance %s: %v", acc, err)
	}
	return b[asset]
}

// mustAmount parses a decimal string into a money.Amount or fails.
func mustAmount(t *testing.T, s string) money.Amount {
	t.Helper()
	a, err := money.Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return a
}

// assertAmount reports when actual != expected using the canonical
// string form so failure messages are readable.
func assertAmount(t *testing.T, field string, expected, actual money.Amount) {
	t.Helper()
	if !actual.Equal(expected) {
		t.Errorf("%s: expected %s, got %s", field, expected, actual)
	}
}

// assertBalance checks Total/Available/Reserved in one shot.
func assertBalance(t *testing.T, label string, bal account.Balance, total, avail, reserved string) {
	t.Helper()
	et := mustAmount(t, total)
	ea := mustAmount(t, avail)
	er := mustAmount(t, reserved)
	assertAmount(t, label+".Total", et, bal.Total)
	assertAmount(t, label+".Available", ea, bal.Available)
	assertAmount(t, label+".Reserved", er, bal.Reserved)
}

// drainEvents consumes events until the deadline or the engine
// closes the channel, returning every event observed.
func (h *testHarness) drainEvents(timeout time.Duration) []Event {
	h.t.Helper()
	var out []Event
	deadline := time.After(timeout)
	for {
		select {
		case ev, ok := <-h.events:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-deadline:
			return out
		}
	}
}

// expectNoEvent blocks for the given timeout and fails if any event
// arrives. Used to assert that a rejection did not leak an event it
// should not have.
func (h *testHarness) expectNoEvent(timeout time.Duration) {
	h.t.Helper()
	select {
	case ev := <-h.events:
		h.t.Fatalf("unexpected event: %+v", ev)
	case <-time.After(timeout):
	}
}

// eventTypeCounts is a convenience for asserting on the shape of an
// event batch without pinning on individual values.
func eventTypeCounts(evs []Event) map[string]int {
	counts := make(map[string]int)
	for _, ev := range evs {
		counts[fmt.Sprintf("%T", ev)]++
	}
	return counts
}
