package domain

import (
	"fmt"
	"time"

	"github.com/cMarianno/clob/internal/money"
)

type Order struct {
	ID        OrderID
	Account   AccountID
	Symbol    Symbol
	Side      Side
	Price     money.Amount
	Quantity  money.Amount
	Remaining money.Amount
	Status    OrderStatus
	TIF       TimeInForce
	CreatedAt time.Time
}

func NewOrder(
	id OrderID,
	account AccountID,
	symbol Symbol,
	side Side,
	price, quantity money.Amount,
	tif TimeInForce,
	createdAt time.Time,
) (Order, error) {
	if id.IsEmpty() {
		return Order{}, fmt.Errorf("%w: order id", ErrEmptyID)
	}
	if account.IsEmpty() {
		return Order{}, fmt.Errorf("%w: account id", ErrEmptyID)
	}
	if symbol.IsEmpty() {
		return Order{}, fmt.Errorf("%w: symbol", ErrEmptyID)
	}
	if !side.IsValid() {
		return Order{}, fmt.Errorf("%w: %s", ErrInvalidSide, side)
	}
	if !tif.IsValid() {
		return Order{}, fmt.Errorf("%w: %s", ErrInvalidTimeInForce, tif)
	}
	if !price.IsPositive() {
		return Order{}, fmt.Errorf("%w: got %s", ErrInvalidPrice, price)
	}
	if !quantity.IsPositive() {
		return Order{}, fmt.Errorf("%w: got %s", ErrInvalidQuantity, quantity)
	}
	return Order{
		ID:        id,
		Account:   account,
		Symbol:    symbol,
		Side:      side,
		Price:     price,
		Quantity:  quantity,
		Remaining: quantity,
		Status:    OrderStatusNew,
		TIF:       tif,
		CreatedAt: createdAt,
	}, nil
}

func (o *Order) IsActive() bool {
	return o.Status == OrderStatusNew || o.Status == OrderStatusPartiallyFilled
}

// Fill applies qty and flips Status; caller clamps qty and settles assets.
func (o *Order) Fill(qty money.Amount) error {
	if !qty.IsPositive() {
		return fmt.Errorf("%w: fill qty %s", ErrInvalidQuantity, qty)
	}
	if !o.IsActive() {
		return fmt.Errorf("%w: cannot fill order in status %s", ErrInvalidState, o.Status)
	}
	if qty.Cmp(o.Remaining) > 0 {
		return fmt.Errorf("%w: fill=%s remaining=%s", ErrFillExceedsRemaining, qty, o.Remaining)
	}
	next, err := o.Remaining.Sub(qty)
	if err != nil {
		return fmt.Errorf("fill: %w", err) // unreachable given checks above
	}
	o.Remaining = next
	if o.Remaining.IsZero() {
		o.Status = OrderStatusFilled
	} else {
		o.Status = OrderStatusPartiallyFilled
	}
	return nil
}

// Cancel is intentionally not idempotent — a double-cancel is a client bug.
func (o *Order) Cancel() error {
	if !o.IsActive() {
		return fmt.Errorf("%w: cannot cancel order in status %s", ErrInvalidState, o.Status)
	}
	o.Status = OrderStatusCanceled
	return nil
}
