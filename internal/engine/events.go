package engine

import (
	"time"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// Event is the sealed sum of facts emitted after state transitions; sends are
// non-blocking, a stalled consumer loses events.
type Event interface {
	isEvent()
	Timestamp() time.Time
}

type OrderPlaced struct {
	OrderID   domain.OrderID
	Account   domain.AccountID
	Symbol    domain.Symbol
	Side      domain.Side
	Price     money.Amount
	Quantity  money.Amount
	Remaining money.Amount
	Status    domain.OrderStatus
	TIF       domain.TimeInForce
	Trades    []domain.Trade
	At        time.Time
}

func (OrderPlaced) isEvent()               {}
func (e OrderPlaced) Timestamp() time.Time { return e.At }

type OrderCanceled struct {
	OrderID   domain.OrderID
	Account   domain.AccountID
	Symbol    domain.Symbol
	Side      domain.Side
	Price     money.Amount
	Remaining money.Amount
	At        time.Time
}

func (OrderCanceled) isEvent()               {}
func (e OrderCanceled) Timestamp() time.Time { return e.At }

// TradeExecuted duplicates OrderPlaced.Trades so tape consumers don't have to filter placements.
type TradeExecuted struct {
	Trade domain.Trade
}

func (TradeExecuted) isEvent()               {}
func (e TradeExecuted) Timestamp() time.Time { return e.Trade.ExecutedAt }

// OrderRejected carries ReasonErr for errors.Is checks (FOK shortfall, reserve failure, overflow...).
type OrderRejected struct {
	OrderID   domain.OrderID
	Account   domain.AccountID
	Symbol    domain.Symbol
	Side      domain.Side
	Price     money.Amount
	Quantity  money.Amount
	TIF       domain.TimeInForce
	Reason    string
	ReasonErr error
	At        time.Time
}

func (OrderRejected) isEvent()               {}
func (e OrderRejected) Timestamp() time.Time { return e.At }
