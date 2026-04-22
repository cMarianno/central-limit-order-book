package engine

import "errors"

var (
	ErrEngineStopped         = errors.New("engine: stopped")
	ErrInstrumentNotFound    = errors.New("engine: instrument not found")
	ErrInvalidCommand        = errors.New("engine: invalid command")
	ErrInsufficientLiquidity = errors.New("engine: insufficient liquidity")
	ErrOverflow              = errors.New("engine: notional overflow")
	// ErrOrderNotFound re-exposes book.ErrOrderNotFound so clients don't import internal/book.
	ErrOrderNotFound = errors.New("engine: order not found")
)
