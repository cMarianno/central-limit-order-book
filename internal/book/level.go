package book

import (
	"container/list"
	"fmt"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// priceLevel is the FIFO queue at a single price. dead means drained but
// still sitting in the heap waiting for purgeTop.
type priceLevel struct {
	price  money.Amount
	orders *list.List
	aggQty money.Amount
	dead   bool
}

func newPriceLevel(price money.Amount) *priceLevel {
	return &priceLevel{
		price:  price,
		orders: list.New(),
	}
}

func (lvl *priceLevel) isEmpty() bool {
	return lvl.orders.Len() == 0
}

func (lvl *priceLevel) push(ord *domain.Order) (*list.Element, error) {
	if lvl.dead {
		return nil, fmt.Errorf("book: push on dead level %s (internal invariant)", lvl.price)
	}
	sum, err := lvl.aggQty.Add(ord.Remaining)
	if err != nil {
		return nil, fmt.Errorf("book: level aggQty overflow at %s: %w", lvl.price, err)
	}
	lvl.aggQty = sum
	return lvl.orders.PushBack(ord), nil
}

func (lvl *priceLevel) remove(el *list.Element) error {
	ord := el.Value.(*domain.Order)
	lvl.orders.Remove(el)
	if ord.Remaining.IsZero() {
		return nil
	}
	diff, err := lvl.aggQty.Sub(ord.Remaining)
	if err != nil {
		return fmt.Errorf("book: level aggQty underflow at %s: %w", lvl.price, err)
	}
	lvl.aggQty = diff
	return nil
}

func (lvl *priceLevel) reduceHead(delta money.Amount) error {
	diff, err := lvl.aggQty.Sub(delta)
	if err != nil {
		return fmt.Errorf("book: level aggQty underflow at %s: %w", lvl.price, err)
	}
	if diff.IsNegative() {
		return fmt.Errorf("book: level aggQty went negative at %s (delta=%s)", lvl.price, delta)
	}
	lvl.aggQty = diff
	return nil
}

func (lvl *priceLevel) head() *domain.Order {
	if lvl.orders.Len() == 0 {
		return nil
	}
	return lvl.orders.Front().Value.(*domain.Order)
}

func (lvl *priceLevel) headElement() *list.Element {
	return lvl.orders.Front()
}
