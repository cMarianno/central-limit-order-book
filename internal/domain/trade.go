package domain

import (
	"fmt"
	"time"

	"github.com/cMarianno/clob/internal/money"
)

// Trade is immutable. Price is the maker's resting price (taker gets any
// price improvement). Accounts are denormalized to spare consumers a lookup.
type Trade struct {
	ID         TradeID
	Symbol     Symbol
	TakerOrder OrderID
	MakerOrder OrderID
	TakerAcct  AccountID
	MakerAcct  AccountID
	TakerSide  Side
	Price      money.Amount
	Quantity   money.Amount
	ExecutedAt time.Time
}

func NewTrade(
	id TradeID,
	symbol Symbol,
	taker, maker OrderID,
	takerAcct, makerAcct AccountID,
	takerSide Side,
	price, quantity money.Amount,
	executedAt time.Time,
) (Trade, error) {
	if id.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: trade id", ErrEmptyID)
	}
	if symbol.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: symbol", ErrEmptyID)
	}
	if taker.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: taker order id", ErrEmptyID)
	}
	if maker.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: maker order id", ErrEmptyID)
	}
	if taker == maker {
		return Trade{}, fmt.Errorf("%w: taker and maker order ids are equal (%s)", ErrInvalidTrade, taker)
	}
	if takerAcct.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: taker account id", ErrEmptyID)
	}
	if makerAcct.IsEmpty() {
		return Trade{}, fmt.Errorf("%w: maker account id", ErrEmptyID)
	}
	if takerAcct == makerAcct {
		return Trade{}, fmt.Errorf("%w: self-trade detected (account %s)", ErrInvalidTrade, takerAcct)
	}
	if !takerSide.IsValid() {
		return Trade{}, fmt.Errorf("%w: %s", ErrInvalidSide, takerSide)
	}
	if !price.IsPositive() {
		return Trade{}, fmt.Errorf("%w: got %s", ErrInvalidPrice, price)
	}
	if !quantity.IsPositive() {
		return Trade{}, fmt.Errorf("%w: got %s", ErrInvalidQuantity, quantity)
	}
	return Trade{
		ID:         id,
		Symbol:     symbol,
		TakerOrder: taker,
		MakerOrder: maker,
		TakerAcct:  takerAcct,
		MakerAcct:  makerAcct,
		TakerSide:  takerSide,
		Price:      price,
		Quantity:   quantity,
		ExecutedAt: executedAt,
	}, nil
}
