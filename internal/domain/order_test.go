package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/money"
)

// newOrderTest is a fixture builder. Tests call it with defaults and
// override the field they care about — keeps the table terse.
func newOrderTest(t *testing.T) Order {
	t.Helper()
	price, err := money.FromUnits(500_000) // 500k BRL
	if err != nil {
		t.Fatalf("FromUnits price: %v", err)
	}
	qty, err := money.FromUnits(1) // 1 BTC
	if err != nil {
		t.Fatalf("FromUnits qty: %v", err)
	}
	o, err := NewOrder(
		"o-1",
		"alice",
		"BTC/BRL",
		SideBuy,
		price,
		qty,
		TimeInForceGTC,
		time.Unix(1_700_000_000, 0).UTC(),
	)
	if err != nil {
		t.Fatalf("newOrderTest: %v", err)
	}
	return o
}

func TestNewOrder_Happy(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	if o.ID != "o-1" {
		t.Errorf("ID: got %s", o.ID)
	}
	if o.Account != "alice" {
		t.Errorf("Account: got %s", o.Account)
	}
	if o.Symbol != "BTC/BRL" {
		t.Errorf("Symbol: got %s", o.Symbol)
	}
	if o.Side != SideBuy {
		t.Errorf("Side: got %s", o.Side)
	}
	if !o.Price.Equal(mustUnits(t, 500_000)) {
		t.Errorf("Price: got %s", o.Price)
	}
	if !o.Quantity.Equal(mustUnits(t, 1)) {
		t.Errorf("Quantity: got %s", o.Quantity)
	}
	if !o.Remaining.Equal(o.Quantity) {
		t.Errorf("Remaining must equal Quantity at construction, got %s vs %s",
			o.Remaining, o.Quantity)
	}
	if o.Status != OrderStatusNew {
		t.Errorf("Status: got %s, want new", o.Status)
	}
	if o.TIF != TimeInForceGTC {
		t.Errorf("TIF: got %s", o.TIF)
	}
	if o.CreatedAt.IsZero() {
		t.Errorf("CreatedAt should be the value passed in, got zero")
	}
}

func TestNewOrder_Invalid(t *testing.T) {
	t.Parallel()

	price := mustUnits(t, 500_000)
	qty := mustUnits(t, 1)
	zero := money.Amount{}
	negPrice, err := price.Neg()
	if err != nil {
		t.Fatalf("neg: %v", err)
	}
	negQty, err := qty.Neg()
	if err != nil {
		t.Fatalf("neg: %v", err)
	}
	now := time.Unix(1, 0).UTC()

	cases := []struct {
		name    string
		id      OrderID
		acct    AccountID
		symbol  Symbol
		side    Side
		price   money.Amount
		qty     money.Amount
		tif     TimeInForce
		wantErr error
	}{
		{"empty id", "", "alice", "BTC/BRL", SideBuy, price, qty, TimeInForceGTC, ErrEmptyID},
		{"empty account", "o-1", "", "BTC/BRL", SideBuy, price, qty, TimeInForceGTC, ErrEmptyID},
		{"empty symbol", "o-1", "alice", "", SideBuy, price, qty, TimeInForceGTC, ErrEmptyID},
		{"invalid side (unknown)", "o-1", "alice", "BTC/BRL", SideUnknown, price, qty, TimeInForceGTC, ErrInvalidSide},
		{"invalid side (range)", "o-1", "alice", "BTC/BRL", Side(99), price, qty, TimeInForceGTC, ErrInvalidSide},
		{"invalid tif", "o-1", "alice", "BTC/BRL", SideBuy, price, qty, TimeInForceUnknown, ErrInvalidTimeInForce},
		{"zero price", "o-1", "alice", "BTC/BRL", SideBuy, zero, qty, TimeInForceGTC, ErrInvalidPrice},
		{"negative price", "o-1", "alice", "BTC/BRL", SideBuy, negPrice, qty, TimeInForceGTC, ErrInvalidPrice},
		{"zero qty", "o-1", "alice", "BTC/BRL", SideBuy, price, zero, TimeInForceGTC, ErrInvalidQuantity},
		{"negative qty", "o-1", "alice", "BTC/BRL", SideBuy, price, negQty, TimeInForceGTC, ErrInvalidQuantity},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewOrder(c.id, c.acct, c.symbol, c.side, c.price, c.qty, c.tif, now)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
		})
	}
}

func TestOrder_IsActive_Table(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status OrderStatus
		active bool
	}{
		{OrderStatusNew, true},
		{OrderStatusPartiallyFilled, true},
		{OrderStatusFilled, false},
		{OrderStatusCanceled, false},
		{OrderStatusRejected, false},
	}
	for _, c := range cases {
		c := c
		t.Run(c.status.String(), func(t *testing.T) {
			t.Parallel()
			o := Order{Status: c.status}
			if got := o.IsActive(); got != c.active {
				t.Errorf("IsActive(%s) = %v, want %v", c.status, got, c.active)
			}
		})
	}
}

// TestOrder_Fill_Partial verifies state after a partial fill: Remaining
// shrinks, Status flips to PartiallyFilled.
func TestOrder_Fill_Partial(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	// Original qty is 1 BTC (raw 1e8). Fill 0.3 BTC.
	fill := money.FromRaw(3_000_0000)
	if err := o.Fill(fill); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if o.Status != OrderStatusPartiallyFilled {
		t.Errorf("status: got %s, want partially_filled", o.Status)
	}
	wantRemaining := money.FromRaw(1_0000_0000 - 3_000_0000)
	if !o.Remaining.Equal(wantRemaining) {
		t.Errorf("remaining: got %s, want %s", o.Remaining, wantRemaining)
	}
}

// TestOrder_Fill_Full drives the order to Filled and checks terminality.
func TestOrder_Fill_Full(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	if err := o.Fill(o.Quantity); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !o.Remaining.IsZero() {
		t.Errorf("remaining: got %s, want 0", o.Remaining)
	}
	if o.Status != OrderStatusFilled {
		t.Errorf("status: got %s, want filled", o.Status)
	}
	if o.IsActive() {
		t.Errorf("filled order must not be active")
	}
}

// TestOrder_Fill_Sequence confirms multiple partials compose into a
// full fill without losing state.
func TestOrder_Fill_Sequence(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	third := money.FromRaw(3_333_3333)
	for i := 0; i < 2; i++ {
		if err := o.Fill(third); err != nil {
			t.Fatalf("fill %d: %v", i, err)
		}
		if o.Status != OrderStatusPartiallyFilled {
			t.Errorf("status after fill %d: got %s", i, o.Status)
		}
	}
	// Drain the remainder exactly.
	if err := o.Fill(o.Remaining); err != nil {
		t.Fatalf("final fill: %v", err)
	}
	if o.Status != OrderStatusFilled {
		t.Errorf("status after full: got %s", o.Status)
	}
}

// TestOrder_Fill_Excess ensures the matcher is prevented from
// over-filling an order.
func TestOrder_Fill_Excess(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	excess := money.FromRaw(1_0000_0001) // 1.00000001 BTC, 1 unit over
	if err := o.Fill(excess); !errors.Is(err, ErrFillExceedsRemaining) {
		t.Fatalf("err = %v, want ErrFillExceedsRemaining", err)
	}
	// State must be untouched on failure.
	if o.Status != OrderStatusNew || !o.Remaining.Equal(o.Quantity) {
		t.Errorf("state mutated on failed fill: status=%s remaining=%s",
			o.Status, o.Remaining)
	}
}

// TestOrder_Fill_InvalidQty rejects zero and negative fills.
func TestOrder_Fill_InvalidQty(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	if err := o.Fill(money.Amount{}); !errors.Is(err, ErrInvalidQuantity) {
		t.Errorf("zero fill err = %v", err)
	}
	neg, err := mustUnits(t, 1).Neg()
	if err != nil {
		t.Fatalf("neg: %v", err)
	}
	if err := o.Fill(neg); !errors.Is(err, ErrInvalidQuantity) {
		t.Errorf("negative fill err = %v", err)
	}
}

// TestOrder_Fill_TerminalBlocked cannot fill an already-terminal order.
func TestOrder_Fill_TerminalBlocked(t *testing.T) {
	t.Parallel()

	for _, status := range []OrderStatus{
		OrderStatusFilled,
		OrderStatusCanceled,
		OrderStatusRejected,
	} {
		status := status
		t.Run(status.String(), func(t *testing.T) {
			t.Parallel()
			o := newOrderTest(t)
			o.Status = status
			err := o.Fill(mustUnits(t, 1))
			if !errors.Is(err, ErrInvalidState) {
				t.Errorf("status=%s fill err = %v, want ErrInvalidState", status, err)
			}
		})
	}
}

// TestOrder_Cancel_Happy covers cancel from New and from
// PartiallyFilled — both valid entry states.
func TestOrder_Cancel_Happy(t *testing.T) {
	t.Parallel()

	t.Run("from new", func(t *testing.T) {
		t.Parallel()
		o := newOrderTest(t)
		if err := o.Cancel(); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if o.Status != OrderStatusCanceled {
			t.Errorf("status: got %s", o.Status)
		}
	})

	t.Run("from partially filled", func(t *testing.T) {
		t.Parallel()
		o := newOrderTest(t)
		if err := o.Fill(money.FromRaw(1_000_0000)); err != nil {
			t.Fatalf("fill: %v", err)
		}
		if err := o.Cancel(); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		if o.Status != OrderStatusCanceled {
			t.Errorf("status: got %s", o.Status)
		}
		// Remaining should be preserved for the engine to release
		// reserved balance.
		if o.Remaining.IsZero() {
			t.Errorf("remaining must be preserved on cancel")
		}
	})
}

// TestOrder_Cancel_Double confirms that cancel is NOT idempotent — a
// double cancel is a client bug and must be surfaced.
func TestOrder_Cancel_Double(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	if err := o.Cancel(); err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	if err := o.Cancel(); !errors.Is(err, ErrInvalidState) {
		t.Errorf("second cancel err = %v, want ErrInvalidState", err)
	}
}

// TestOrder_Cancel_OnFilled blocks the op on a terminal Filled order.
func TestOrder_Cancel_OnFilled(t *testing.T) {
	t.Parallel()

	o := newOrderTest(t)
	if err := o.Fill(o.Quantity); err != nil {
		t.Fatalf("fill: %v", err)
	}
	if err := o.Cancel(); !errors.Is(err, ErrInvalidState) {
		t.Errorf("cancel-on-filled err = %v, want ErrInvalidState", err)
	}
}

// mustUnits is a tiny helper to keep money.FromUnits calls inline in
// tables without shadowing t.Fatalf nodes.
func mustUnits(t *testing.T, units int64) money.Amount {
	t.Helper()
	a, err := money.FromUnits(units)
	if err != nil {
		t.Fatalf("FromUnits(%d): %v", units, err)
	}
	return a
}
