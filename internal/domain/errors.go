package domain

import "errors"

var (
	ErrEmptyID              = errors.New("domain: identifier is empty")
	ErrInvalidSide          = errors.New("domain: invalid side")
	ErrInvalidOrderStatus   = errors.New("domain: invalid order status")
	ErrInvalidTimeInForce   = errors.New("domain: invalid time-in-force")
	ErrInvalidInstrument    = errors.New("domain: invalid instrument")
	ErrInvalidPrice         = errors.New("domain: price must be positive")
	ErrInvalidQuantity      = errors.New("domain: quantity must be positive")
	ErrInvalidState         = errors.New("domain: invalid order state transition")
	ErrFillExceedsRemaining = errors.New("domain: fill quantity exceeds remaining")
	ErrInvalidTrade         = errors.New("domain: invalid trade")
)
