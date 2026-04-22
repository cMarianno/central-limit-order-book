package book

import "errors"

var (
	ErrOrderNotFound  = errors.New("book: order not found")
	ErrDuplicateOrder = errors.New("book: duplicate order id")
	ErrInvalidSide    = errors.New("book: invalid side")
	ErrBookEmpty      = errors.New("book: side is empty")
	ErrSymbolMismatch = errors.New("book: symbol mismatch")
	ErrInvalidOrder   = errors.New("book: invalid order")
)
