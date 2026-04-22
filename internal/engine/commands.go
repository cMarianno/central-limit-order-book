package engine

import (
	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/book"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// Command is the sealed sum of requests dispatched by Run; each variant
// carries a cap=1 reply channel so the actor never blocks on send.
type Command interface {
	isCommand()
}

type placeCmd struct {
	account  domain.AccountID
	symbol   domain.Symbol
	side     domain.Side
	price    money.Amount
	quantity money.Amount
	tif      domain.TimeInForce
	reply    chan PlaceResult
}

func (placeCmd) isCommand() {}

type cancelCmd struct {
	orderID domain.OrderID
	reply   chan CancelResult
}

func (cancelCmd) isCommand() {}

type creditCmd struct {
	account domain.AccountID
	asset   domain.Asset
	amount  money.Amount
	reply   chan error
}

func (creditCmd) isCommand() {}

type debitCmd struct {
	account domain.AccountID
	asset   domain.Asset
	amount  money.Amount
	reply   chan error
}

func (debitCmd) isCommand() {}

type balanceCmd struct {
	account domain.AccountID
	reply   chan balanceResult
}

func (balanceCmd) isCommand() {}

type balanceResult struct {
	balances map[domain.Asset]account.Balance
	err      error
}

type bookCmd struct {
	symbol domain.Symbol
	depth  int
	reply  chan bookResult
}

func (bookCmd) isCommand() {}

type bookResult struct {
	snapshot book.Snapshot
	err      error
}

type ordersByAccountCmd struct {
	account domain.AccountID
	reply   chan []domain.Order
}

func (ordersByAccountCmd) isCommand() {}

type tradesCmd struct {
	symbol domain.Symbol
	limit  int
	reply  chan tradesResult
}

func (tradesCmd) isCommand() {}

type tradesResult struct {
	trades []domain.Trade
	err    error
}

type tradesByAccountCmd struct {
	account domain.AccountID
	limit   int
	reply   chan []domain.Trade
}

func (tradesByAccountCmd) isCommand() {}

// PlaceResult: Err non-nil on rejection; OrderID may be empty (validation) or set (post-ID).
type PlaceResult struct {
	OrderID   domain.OrderID
	Status    domain.OrderStatus
	Remaining money.Amount
	Trades    []domain.Trade
	Err       error
}

// CancelResult carries the released amount and the asset (quote for buy, base for sell).
type CancelResult struct {
	Order    domain.Order
	Asset    domain.Asset
	Released money.Amount
	Err      error
}
