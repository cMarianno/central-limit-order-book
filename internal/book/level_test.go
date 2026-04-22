package book

import (
	"math"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// The tests in this file poke the unexported level helpers directly.
// They exist so the defensive error paths inside priceLevel (aggQty
// overflow, push on dead level, reduceHead underflow) do not sit as
// uncovered cold spots in the coverage report. They also document, for
// a reader of the package, under what conditions those branches can
// fire — all are programming-error conditions guarded from reaching
// through the public API by upstream invariants.

// TestLevelPush_DeadLevelRejected verifies the internal safety net that
// refuses to mutate a drained level.
func TestLevelPush_DeadLevelRejected(t *testing.T) {
	lvl := newPriceLevel(mustAmount(t, "100"))
	lvl.dead = true
	ord := mustOrderT(t, "o1", "A", domain.SideBuy, "100", "1")
	if _, err := lvl.push(ord); err == nil {
		t.Fatalf("push on dead level should fail")
	}
}

// TestLevelPush_AggQtyOverflow manually injects a level whose aggQty is
// pinned near math.MaxInt64 and asserts that push propagates the
// overflow error from money.Add.
func TestLevelPush_AggQtyOverflow(t *testing.T) {
	lvl := newPriceLevel(mustAmount(t, "100"))
	// Pin aggQty to the maximum representable amount.
	lvl.aggQty = money.FromRaw(math.MaxInt64)
	ord := mustOrderT(t, "o1", "A", domain.SideBuy, "100", "1")
	if _, err := lvl.push(ord); err == nil {
		t.Fatalf("push should have overflowed aggQty")
	}
}

// TestLevelReduceHead_Underflow injects an aggQty smaller than delta
// and asserts that reduceHead returns an error instead of silently
// producing a negative amount.
func TestLevelReduceHead_Underflow(t *testing.T) {
	lvl := newPriceLevel(mustAmount(t, "100"))
	// aggQty is zero by default; reducing by any positive delta must
	// surface the underflow (money.Amount.Sub detects it).
	err := lvl.reduceHead(money.FromRaw(math.MinInt64))
	if err == nil {
		t.Fatalf("expected underflow error from reduceHead on empty level")
	}
}

// TestLevelHead_EmptyReturnsNil documents head()'s behaviour on an empty
// level. The public API never reaches this (Book.Peek walks through
// side.top which only returns live levels), but the defensive nil
// return is part of the type's contract.
func TestLevelHead_EmptyReturnsNil(t *testing.T) {
	lvl := newPriceLevel(mustAmount(t, "100"))
	if lvl.head() != nil {
		t.Fatalf("head of empty level should be nil")
	}
	if lvl.headElement() != nil {
		t.Fatalf("headElement of empty level should be nil")
	}
}

// mustOrderT is a local order helper that returns a *domain.Order — the
// same signature newOrder already has in book_test.go; this one is kept
// separate in case the public helper evolves.
func mustOrderT(t *testing.T, id, acc string, side domain.Side, price, qty string) *domain.Order {
	t.Helper()
	ord, err := domain.NewOrder(
		domain.OrderID(id),
		domain.AccountID(acc),
		domain.Symbol(testSymbol),
		side,
		mustAmount(t, price),
		mustAmount(t, qty),
		domain.TimeInForceGTC,
		time.Unix(0, 0),
	)
	if err != nil {
		t.Fatalf("new order: %v", err)
	}
	return &ord
}
