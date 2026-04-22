package engine

import (
	"errors"
	"testing"

	"github.com/cMarianno/clob/internal/domain"
)

func TestQuery_BookSnapshot_DepthZero_ReturnsAll(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "510000", "0.5", domain.TimeInForceGTC)
	h.place(alice, domain.SideBuy, "490000", "0.5", domain.TimeInForceGTC)

	snap, err := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Asks) != 2 || len(snap.Bids) != 1 {
		t.Fatalf("expected 2 asks + 1 bid, got %d/%d", len(snap.Asks), len(snap.Bids))
	}
	// Best ask first.
	assertAmount(t, "asks[0].Price", mustAmount(t, "500000"), snap.Asks[0].Price)
	assertAmount(t, "asks[1].Price", mustAmount(t, "510000"), snap.Asks[1].Price)
	assertAmount(t, "bids[0].Price", mustAmount(t, "490000"), snap.Bids[0].Price)
}

func TestQuery_BookSnapshot_DepthLimit(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	h.place(bob, domain.SideSell, "500000", "0.25", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "510000", "0.25", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "520000", "0.25", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "530000", "0.25", domain.TimeInForceGTC)

	snap, err := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 2)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Asks) != 2 {
		t.Fatalf("expected 2 asks (depth-limited), got %d", len(snap.Asks))
	}
	assertAmount(t, "asks[0].Price", mustAmount(t, "500000"), snap.Asks[0].Price)
	assertAmount(t, "asks[1].Price", mustAmount(t, "510000"), snap.Asks[1].Price)
}

func TestQuery_BookSnapshot_UnknownSymbol(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.BookSnapshot(h.ctx, domain.Symbol("NOPE/NADA"), 0)
	if !errors.Is(err, ErrInstrumentNotFound) {
		t.Fatalf("expected ErrInstrumentNotFound, got %v", err)
	}
}

func TestQuery_Balance_EmptyAccount(t *testing.T) {
	h := newTestHarness(t)
	bals, err := h.engine.Balance(h.ctx, alice)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if len(bals) != 0 {
		t.Errorf("expected empty map, got %d entries", len(bals))
	}
}

func TestQuery_OrdersByAccount_FindsResting(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "1000000")
	h.mustCredit(alice, assetBTC, "1")
	h.place(alice, domain.SideBuy, "490000", "0.5", domain.TimeInForceGTC)
	h.place(alice, domain.SideBuy, "480000", "1", domain.TimeInForceGTC)
	h.place(alice, domain.SideSell, "600000", "0.5", domain.TimeInForceGTC)

	orders, err := h.engine.OrdersByAccount(h.ctx, alice)
	if err != nil {
		t.Fatalf("OrdersByAccount: %v", err)
	}
	if len(orders) != 3 {
		t.Fatalf("expected 3 orders, got %d", len(orders))
	}
}

func TestQuery_OrdersByAccount_Empty(t *testing.T) {
	h := newTestHarness(t)
	orders, err := h.engine.OrdersByAccount(h.ctx, alice)
	if err != nil {
		t.Fatalf("OrdersByAccount: %v", err)
	}
	if len(orders) != 0 {
		t.Errorf("expected empty, got %d", len(orders))
	}
}

func TestQuery_Trades_Limit(t *testing.T) {
	h := newTestHarness(t)
	// Generate 3 trades.
	h.mustCredit(bob, assetBTC, "3")
	h.mustCredit(alice, assetBRL, "1500000")
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	// Alice takes all 3 in one go.
	h.place(alice, domain.SideBuy, "500000", "3", domain.TimeInForceGTC)

	all, err := h.engine.Trades(h.ctx, symbolBTCBRL, 0)
	if err != nil {
		t.Fatalf("trades: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 trades, got %d", len(all))
	}

	tail, err := h.engine.Trades(h.ctx, symbolBTCBRL, 2)
	if err != nil {
		t.Fatalf("trades tail: %v", err)
	}
	if len(tail) != 2 {
		t.Fatalf("expected 2 trades, got %d", len(tail))
	}
	// The tail should be the two most recent (last two in log).
	if tail[0].ID != all[1].ID || tail[1].ID != all[2].ID {
		t.Errorf("tail out of order: got %s,%s want %s,%s",
			tail[0].ID, tail[1].ID, all[1].ID, all[2].ID)
	}
}

func TestQuery_Trades_UnknownSymbol(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.Trades(h.ctx, domain.Symbol("UNK/NO"), 0)
	if !errors.Is(err, ErrInstrumentNotFound) {
		t.Fatalf("expected ErrInstrumentNotFound, got %v", err)
	}
}

func TestQuery_TradesByAccount(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)

	aliceTrades, err := h.engine.TradesByAccount(h.ctx, alice, 0)
	if err != nil {
		t.Fatalf("TradesByAccount: %v", err)
	}
	if len(aliceTrades) != 1 {
		t.Fatalf("expected 1 trade for alice, got %d", len(aliceTrades))
	}
	if aliceTrades[0].TakerAcct != alice {
		t.Errorf("expected alice as taker, got %s", aliceTrades[0].TakerAcct)
	}

	bobTrades, err := h.engine.TradesByAccount(h.ctx, bob, 0)
	if err != nil {
		t.Fatalf("TradesByAccount bob: %v", err)
	}
	if len(bobTrades) != 1 {
		t.Fatalf("expected 1 trade for bob, got %d", len(bobTrades))
	}
	if bobTrades[0].MakerAcct != bob {
		t.Errorf("expected bob as maker, got %s", bobTrades[0].MakerAcct)
	}

	// Carol has no trades.
	carolTrades, err := h.engine.TradesByAccount(h.ctx, carol, 0)
	if err != nil {
		t.Fatalf("TradesByAccount carol: %v", err)
	}
	if len(carolTrades) != 0 {
		t.Errorf("expected empty, got %d", len(carolTrades))
	}
}

func TestQuery_Credit_Debit_RoundTrip(t *testing.T) {
	h := newTestHarness(t)
	if err := h.engine.Credit(h.ctx, alice, assetBRL, mustAmount(t, "1000")); err != nil {
		t.Fatalf("credit: %v", err)
	}
	assertBalance(t, "after credit", h.balance(alice, assetBRL), "1000", "1000", "0")
	if err := h.engine.Debit(h.ctx, alice, assetBRL, mustAmount(t, "300")); err != nil {
		t.Fatalf("debit: %v", err)
	}
	assertBalance(t, "after debit", h.balance(alice, assetBRL), "700", "700", "0")
}
