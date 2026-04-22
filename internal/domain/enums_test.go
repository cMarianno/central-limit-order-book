package domain

import (
	"errors"
	"testing"
)

// TestSide_String pins the canonical textual form for every Side value,
// including the SideUnknown zero so a regression that changes
// "unknown" to an empty string surfaces in tests.
func TestSide_String(t *testing.T) {
	t.Parallel()

	cases := []struct {
		side Side
		want string
	}{
		{SideUnknown, "unknown"},
		{SideBuy, "buy"},
		{SideSell, "sell"},
		{Side(99), "unknown"}, // out-of-range collapses to unknown
	}
	for _, c := range cases {
		if got := c.side.String(); got != c.want {
			t.Errorf("Side(%d).String() = %q, want %q", c.side, got, c.want)
		}
	}
}

// TestSide_IsValid ensures only SideBuy and SideSell are valid; the zero
// value and out-of-range values are rejected.
func TestSide_IsValid(t *testing.T) {
	t.Parallel()

	if SideUnknown.IsValid() {
		t.Errorf("SideUnknown must not be valid")
	}
	if !SideBuy.IsValid() {
		t.Errorf("SideBuy must be valid")
	}
	if !SideSell.IsValid() {
		t.Errorf("SideSell must be valid")
	}
	if Side(42).IsValid() {
		t.Errorf("out-of-range Side must not be valid")
	}
}

// TestSide_Opposite covers the documented behaviour, including the
// design decision that Opposite(SideUnknown) == SideUnknown: the
// function is deliberately total and never panics, because callers can
// detect the bad input with IsValid.
func TestSide_Opposite(t *testing.T) {
	t.Parallel()

	if got := SideBuy.Opposite(); got != SideSell {
		t.Errorf("SideBuy.Opposite() = %s, want sell", got)
	}
	if got := SideSell.Opposite(); got != SideBuy {
		t.Errorf("SideSell.Opposite() = %s, want buy", got)
	}
	if got := SideUnknown.Opposite(); got != SideUnknown {
		t.Errorf("SideUnknown.Opposite() must stay unknown, got %s", got)
	}
	if got := Side(99).Opposite(); got != SideUnknown {
		t.Errorf("out-of-range Side.Opposite() must collapse to unknown, got %s", got)
	}
}

// TestSide_MarshalUnmarshalRoundTrip verifies that for every valid
// side, MarshalText followed by UnmarshalText recovers the original
// value.
func TestSide_MarshalUnmarshalRoundTrip(t *testing.T) {
	t.Parallel()

	for _, s := range []Side{SideBuy, SideSell} {
		data, err := s.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%s) unexpected err: %v", s, err)
		}
		var back Side
		if err := back.UnmarshalText(data); err != nil {
			t.Fatalf("UnmarshalText(%q) unexpected err: %v", data, err)
		}
		if back != s {
			t.Errorf("round-trip changed value: %s -> %s", s, back)
		}
	}
}

// TestSide_MarshalInvalid confirms MarshalText refuses to emit an
// invalid side on the wire so the bug stays local.
func TestSide_MarshalInvalid(t *testing.T) {
	t.Parallel()

	if _, err := SideUnknown.MarshalText(); !errors.Is(err, ErrInvalidSide) {
		t.Errorf("SideUnknown.MarshalText err = %v, want ErrInvalidSide", err)
	}
	if _, err := Side(99).MarshalText(); !errors.Is(err, ErrInvalidSide) {
		t.Errorf("Side(99).MarshalText err = %v, want ErrInvalidSide", err)
	}
}

// TestSide_UnmarshalInvalid rejects any token other than buy / sell.
func TestSide_UnmarshalInvalid(t *testing.T) {
	t.Parallel()

	cases := []string{"", "BUY", "Sell", "unknown", "long"}
	for _, in := range cases {
		var s Side
		if err := s.UnmarshalText([]byte(in)); !errors.Is(err, ErrInvalidSide) {
			t.Errorf("UnmarshalText(%q) err = %v, want ErrInvalidSide", in, err)
		}
	}
}

// TestOrderStatus_String pins canonical tokens.
func TestOrderStatus_String(t *testing.T) {
	t.Parallel()

	cases := []struct {
		s    OrderStatus
		want string
	}{
		{OrderStatusUnknown, "unknown"},
		{OrderStatusNew, "new"},
		{OrderStatusPartiallyFilled, "partially_filled"},
		{OrderStatusFilled, "filled"},
		{OrderStatusCanceled, "canceled"},
		{OrderStatusRejected, "rejected"},
		{OrderStatus(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.s.String(); got != c.want {
			t.Errorf("OrderStatus(%d).String() = %q, want %q", c.s, got, c.want)
		}
	}
}

// TestOrderStatus_IsValid_IsTerminal covers both predicates.
func TestOrderStatus_IsValid_IsTerminal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		s                OrderStatus
		valid, terminal  bool
	}{
		{OrderStatusUnknown, false, false},
		{OrderStatusNew, true, false},
		{OrderStatusPartiallyFilled, true, false},
		{OrderStatusFilled, true, true},
		{OrderStatusCanceled, true, true},
		{OrderStatusRejected, true, true},
		{OrderStatus(99), false, false},
	}
	for _, c := range cases {
		if got := c.s.IsValid(); got != c.valid {
			t.Errorf("OrderStatus(%s).IsValid() = %v, want %v", c.s, got, c.valid)
		}
		if got := c.s.IsTerminal(); got != c.terminal {
			t.Errorf("OrderStatus(%s).IsTerminal() = %v, want %v", c.s, got, c.terminal)
		}
	}
}

// TestOrderStatus_MarshalUnmarshalRoundTrip covers every valid status.
func TestOrderStatus_MarshalUnmarshalRoundTrip(t *testing.T) {
	t.Parallel()

	for _, s := range []OrderStatus{
		OrderStatusNew,
		OrderStatusPartiallyFilled,
		OrderStatusFilled,
		OrderStatusCanceled,
		OrderStatusRejected,
	} {
		data, err := s.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%s) unexpected err: %v", s, err)
		}
		var back OrderStatus
		if err := back.UnmarshalText(data); err != nil {
			t.Fatalf("UnmarshalText(%q) unexpected err: %v", data, err)
		}
		if back != s {
			t.Errorf("round-trip changed value: %s -> %s", s, back)
		}
	}
}

// TestOrderStatus_MarshalInvalid ensures invalid values never reach the
// wire.
func TestOrderStatus_MarshalInvalid(t *testing.T) {
	t.Parallel()

	if _, err := OrderStatusUnknown.MarshalText(); !errors.Is(err, ErrInvalidOrderStatus) {
		t.Errorf("OrderStatusUnknown.MarshalText err = %v", err)
	}
	if _, err := OrderStatus(42).MarshalText(); !errors.Is(err, ErrInvalidOrderStatus) {
		t.Errorf("OrderStatus(42).MarshalText err = %v", err)
	}
}

// TestOrderStatus_UnmarshalInvalid rejects unknown tokens.
func TestOrderStatus_UnmarshalInvalid(t *testing.T) {
	t.Parallel()

	cases := []string{"", "NEW", "active", "partial", "unknown"}
	for _, in := range cases {
		var s OrderStatus
		if err := s.UnmarshalText([]byte(in)); !errors.Is(err, ErrInvalidOrderStatus) {
			t.Errorf("UnmarshalText(%q) err = %v", in, err)
		}
	}
}

// TestTimeInForce_String_IsValid covers both helpers on the enum.
func TestTimeInForce_String_IsValid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		t     TimeInForce
		word  string
		valid bool
	}{
		{TimeInForceUnknown, "unknown", false},
		{TimeInForceGTC, "gtc", true},
		{TimeInForceIOC, "ioc", true},
		{TimeInForceFOK, "fok", true},
		{TimeInForce(9), "unknown", false},
	}
	for _, c := range cases {
		if got := c.t.String(); got != c.word {
			t.Errorf("TimeInForce(%d).String() = %q, want %q", c.t, got, c.word)
		}
		if got := c.t.IsValid(); got != c.valid {
			t.Errorf("TimeInForce(%d).IsValid() = %v, want %v", c.t, got, c.valid)
		}
	}
}

// TestTimeInForce_MarshalUnmarshalRoundTrip covers every valid TIF.
func TestTimeInForce_MarshalUnmarshalRoundTrip(t *testing.T) {
	t.Parallel()

	for _, tif := range []TimeInForce{TimeInForceGTC, TimeInForceIOC, TimeInForceFOK} {
		data, err := tif.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%s) unexpected err: %v", tif, err)
		}
		var back TimeInForce
		if err := back.UnmarshalText(data); err != nil {
			t.Fatalf("UnmarshalText(%q) unexpected err: %v", data, err)
		}
		if back != tif {
			t.Errorf("round-trip changed value: %s -> %s", tif, back)
		}
	}
}

// TestTimeInForce_MarshalInvalid protects the wire from Unknown.
func TestTimeInForce_MarshalInvalid(t *testing.T) {
	t.Parallel()

	if _, err := TimeInForceUnknown.MarshalText(); !errors.Is(err, ErrInvalidTimeInForce) {
		t.Errorf("TimeInForceUnknown.MarshalText err = %v", err)
	}
}

// TestTimeInForce_UnmarshalInvalid rejects unknown tokens.
func TestTimeInForce_UnmarshalInvalid(t *testing.T) {
	t.Parallel()

	cases := []string{"", "GTC", "good_till_canceled", "day"}
	for _, in := range cases {
		var tif TimeInForce
		if err := tif.UnmarshalText([]byte(in)); !errors.Is(err, ErrInvalidTimeInForce) {
			t.Errorf("UnmarshalText(%q) err = %v", in, err)
		}
	}
}
