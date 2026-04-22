package money

import "errors"

var (
	ErrOverflow       = errors.New("money: arithmetic overflow")
	ErrParse          = errors.New("money: invalid amount syntax")
	ErrNegative       = errors.New("money: negative amount not allowed")
	ErrDivisionByZero = errors.New("money: division by zero")
)
