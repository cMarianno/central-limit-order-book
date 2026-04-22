package engine

import (
	"errors"
	"testing"

	"github.com/cMarianno/clob/internal/domain"
)

func TestCancel_Buy_ReleasesQuote(t *testing.T) {
	h := newTestHarness(t)

	// Alice rests 1 BTC buy at 500k; 500k BRL should be reserved.
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	assertBalance(t, "alice BRL pre-cancel", h.balance(alice, assetBRL), "500000", "0", "500000")

	res := h.cancel(buy.OrderID)
	if res.Err != nil {
		t.Fatalf("cancel failed: %v", res.Err)
	}
	assertAmount(t, "Released", mustAmount(t, "500000"), res.Released)
	if res.Asset != assetBRL {
		t.Errorf("expected asset=BRL, got %s", res.Asset)
	}
	if res.Order.Status != domain.OrderStatusCanceled {
		t.Errorf("expected Canceled, got %s", res.Order.Status)
	}
	assertBalance(t, "alice BRL post-cancel", h.balance(alice, assetBRL), "500000", "500000", "0")
}

func TestCancel_Sell_ReleasesBase(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	sell := h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	assertBalance(t, "bob BTC pre-cancel", h.balance(bob, assetBTC), "1", "0", "1")

	res := h.cancel(sell.OrderID)
	if res.Err != nil {
		t.Fatalf("cancel failed: %v", res.Err)
	}
	if res.Asset != assetBTC {
		t.Errorf("expected asset=BTC, got %s", res.Asset)
	}
	assertAmount(t, "Released", mustAmount(t, "1"), res.Released)
	assertBalance(t, "bob BTC post-cancel", h.balance(bob, assetBTC), "1", "1", "0")
}

func TestCancel_PartiallyFilled_ReleasesOnlyRemaining(t *testing.T) {
	h := newTestHarness(t)

	// Bob has 0.5 BTC, offers 0.5 at 500k.
	h.mustCredit(bob, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)

	// Alice wants 1 BTC at 500k: takes Bob's 0.5 and rests 0.5.
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if buy.Status != domain.OrderStatusPartiallyFilled {
		t.Fatalf("precondition: expected PartiallyFilled, got %s", buy.Status)
	}
	// Alice reserved 500k, consumed 250k via trade, resting
	// reservation: 250k.
	assertBalance(t, "alice BRL pre-cancel", h.balance(alice, assetBRL), "250000", "0", "250000")

	res := h.cancel(buy.OrderID)
	if res.Err != nil {
		t.Fatalf("cancel failed: %v", res.Err)
	}
	assertAmount(t, "Released", mustAmount(t, "250000"), res.Released)
	assertBalance(t, "alice BRL post-cancel", h.balance(alice, assetBRL), "250000", "250000", "0")
}

func TestCancel_NotFound(t *testing.T) {
	h := newTestHarness(t)
	res := h.cancel(domain.OrderID("never-existed"))
	if !errors.Is(res.Err, ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", res.Err)
	}
}

func TestCancel_AlreadyFilled(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if buy.Status != domain.OrderStatusFilled {
		t.Fatalf("precondition: expected Filled, got %s", buy.Status)
	}
	// After a full fill the order is not in the book anymore.
	res := h.cancel(buy.OrderID)
	if !errors.Is(res.Err, ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound on filled order, got %v", res.Err)
	}
}

func TestCancel_DoubleCancelFails(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	first := h.cancel(buy.OrderID)
	if first.Err != nil {
		t.Fatalf("first cancel failed: %v", first.Err)
	}
	second := h.cancel(buy.OrderID)
	if !errors.Is(second.Err, ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound on second cancel, got %v", second.Err)
	}
}
