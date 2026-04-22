// Package domain: value types shared by engine, book, and account.
package domain

import "fmt"

// Side is buy/sell. Zero value is SideUnknown so a forgotten field is invalid.
type Side uint8

const (
	SideUnknown Side = iota
	SideBuy
	SideSell
)

func (s Side) String() string {
	switch s {
	case SideBuy:
		return "buy"
	case SideSell:
		return "sell"
	default:
		return "unknown"
	}
}

func (s Side) IsValid() bool {
	return s == SideBuy || s == SideSell
}

// Opposite is total: Unknown maps to Unknown so callers don't panic.
func (s Side) Opposite() Side {
	switch s {
	case SideBuy:
		return SideSell
	case SideSell:
		return SideBuy
	default:
		return SideUnknown
	}
}

func (s Side) MarshalText() ([]byte, error) {
	if !s.IsValid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidSide, s)
	}
	return []byte(s.String()), nil
}

func (s *Side) UnmarshalText(data []byte) error {
	switch string(data) {
	case "buy":
		*s = SideBuy
	case "sell":
		*s = SideSell
	default:
		return fmt.Errorf("%w: %q", ErrInvalidSide, string(data))
	}
	return nil
}

// OrderStatus: New -> PartiallyFilled -> Filled, or -> Canceled; Rejected is construction-only terminal.
type OrderStatus uint8

const (
	OrderStatusUnknown OrderStatus = iota
	OrderStatusNew
	OrderStatusPartiallyFilled
	OrderStatusFilled
	OrderStatusCanceled
	OrderStatusRejected
)

func (s OrderStatus) String() string {
	switch s {
	case OrderStatusNew:
		return "new"
	case OrderStatusPartiallyFilled:
		return "partially_filled"
	case OrderStatusFilled:
		return "filled"
	case OrderStatusCanceled:
		return "canceled"
	case OrderStatusRejected:
		return "rejected"
	default:
		return "unknown"
	}
}

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusNew,
		OrderStatusPartiallyFilled,
		OrderStatusFilled,
		OrderStatusCanceled,
		OrderStatusRejected:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsTerminal() bool {
	return s == OrderStatusFilled || s == OrderStatusCanceled || s == OrderStatusRejected
}

func (s OrderStatus) MarshalText() ([]byte, error) {
	if !s.IsValid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidOrderStatus, s)
	}
	return []byte(s.String()), nil
}

func (s *OrderStatus) UnmarshalText(data []byte) error {
	switch string(data) {
	case "new":
		*s = OrderStatusNew
	case "partially_filled":
		*s = OrderStatusPartiallyFilled
	case "filled":
		*s = OrderStatusFilled
	case "canceled":
		*s = OrderStatusCanceled
	case "rejected":
		*s = OrderStatusRejected
	default:
		return fmt.Errorf("%w: %q", ErrInvalidOrderStatus, string(data))
	}
	return nil
}

// TimeInForce: only GTC is exercised by default; IOC and FOK are also wired.
type TimeInForce uint8

const (
	TimeInForceUnknown TimeInForce = iota
	TimeInForceGTC
	TimeInForceIOC
	TimeInForceFOK
)

func (t TimeInForce) String() string {
	switch t {
	case TimeInForceGTC:
		return "gtc"
	case TimeInForceIOC:
		return "ioc"
	case TimeInForceFOK:
		return "fok"
	default:
		return "unknown"
	}
}

func (t TimeInForce) IsValid() bool {
	return t == TimeInForceGTC || t == TimeInForceIOC || t == TimeInForceFOK
}

func (t TimeInForce) MarshalText() ([]byte, error) {
	if !t.IsValid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidTimeInForce, t)
	}
	return []byte(t.String()), nil
}

func (t *TimeInForce) UnmarshalText(data []byte) error {
	switch string(data) {
	case "gtc":
		*t = TimeInForceGTC
	case "ioc":
		*t = TimeInForceIOC
	case "fok":
		*t = TimeInForceFOK
	default:
		return fmt.Errorf("%w: %q", ErrInvalidTimeInForce, string(data))
	}
	return nil
}
