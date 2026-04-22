// Package engine: single-goroutine matching engine actor.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/book"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

const (
	defaultCommandBuffer = 128
	defaultEventBuffer   = 256
)

// Accounts is the balance ledger the engine talks to.
type Accounts interface {
	Credit(acc domain.AccountID, asset domain.Asset, amount money.Amount) error
	Debit(acc domain.AccountID, asset domain.Asset, amount money.Amount) error
	Reserve(acc domain.AccountID, asset domain.Asset, amount money.Amount) error
	Release(acc domain.AccountID, asset domain.Asset, amount money.Amount) error
	Transfer(from, to domain.AccountID, asset domain.Asset, amount money.Amount) error
	GetBalance(acc domain.AccountID, asset domain.Asset) (account.Balance, error)
	GetAllBalances(acc domain.AccountID) map[domain.Asset]account.Balance
}

type Engine struct {
	accounts    Accounts
	instruments Instruments
	clock       Clock
	idgen       IDGen
	logger      *slog.Logger

	commandBuffer int
	eventBuffer   int

	commands chan Command
	events   chan Event

	runOnce   sync.Once
	closeOnce sync.Once

	// stopped is closed on Run exit so wrappers can distinguish engine shutdown from caller ctx cancel.
	stopped chan struct{}

	// Only Run's goroutine touches these.
	books  map[domain.Symbol]*book.Book
	trades map[domain.Symbol][]domain.Trade
}

func New(accounts Accounts, instruments Instruments, opts ...Option) *Engine {
	e := &Engine{
		accounts:      accounts,
		instruments:   instruments,
		clock:         SystemClock{},
		idgen:         NewRandomIDGen("", ""),
		logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		commandBuffer: defaultCommandBuffer,
		eventBuffer:   defaultEventBuffer,
		stopped:       make(chan struct{}),
		books:         make(map[domain.Symbol]*book.Book),
		trades:        make(map[domain.Symbol][]domain.Trade),
	}
	for _, opt := range opts {
		opt(e)
	}
	e.commands = make(chan Command, e.commandBuffer)
	e.events = make(chan Event, e.eventBuffer)
	return e
}

func (e *Engine) Events() <-chan Event { return e.events }

// Run blocks until ctx is cancelled; closes the event channel on exit. Not re-entrant.
func (e *Engine) Run(ctx context.Context) error {
	var runErr error
	started := false
	e.runOnce.Do(func() {
		started = true
		defer close(e.events)
		defer close(e.stopped)

		e.logger.Info("engine.Run started",
			slog.Int("cmd_buffer", e.commandBuffer),
			slog.Int("ev_buffer", e.eventBuffer),
		)

		for {
			select {
			case <-ctx.Done():
				e.logger.Info("engine.Run stopping", slog.String("reason", ctx.Err().Error()))
				runErr = ctx.Err()
				return
			case cmd, ok := <-e.commands:
				if !ok {
					e.logger.Info("engine.Run stopping", slog.String("reason", "commands channel closed"))
					return
				}
				e.dispatch(cmd)
			}
		}
	})
	if !started {
		return nil
	}
	return runErr
}

func (e *Engine) dispatch(cmd Command) {
	switch c := cmd.(type) {
	case placeCmd:
		c.reply <- e.handlePlace(c)
	case cancelCmd:
		c.reply <- e.handleCancel(c)
	case creditCmd:
		c.reply <- e.handleCredit(c)
	case debitCmd:
		c.reply <- e.handleDebit(c)
	case balanceCmd:
		c.reply <- e.handleBalance(c)
	case bookCmd:
		c.reply <- e.handleBook(c)
	case ordersByAccountCmd:
		c.reply <- e.handleOrdersByAccount(c)
	case tradesCmd:
		c.reply <- e.handleTrades(c)
	case tradesByAccountCmd:
		c.reply <- e.handleTradesByAccount(c)
	default:
		// unreachable: Command is sealed
		e.logger.Error("engine.dispatch unknown command", slog.Any("cmd", cmd))
	}
}

func (e *Engine) send(ctx context.Context, cmd Command) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return ErrEngineStopped
	case e.commands <- cmd:
		return nil
	}
}

// FIXME: dropped events need a counter once metrics land
func (e *Engine) emit(ev Event) {
	select {
	case e.events <- ev:
	default:
		e.logger.Debug("engine.emit dropped event (buffer full)",
			slog.Any("event_type", fmt.Sprintf("%T", ev)),
		)
	}
}

func (e *Engine) bookFor(sym domain.Symbol) (*book.Book, error) {
	if _, ok := e.instruments.Lookup(sym); !ok {
		return nil, fmt.Errorf("%w: %s", ErrInstrumentNotFound, sym)
	}
	bk, ok := e.books[sym]
	if !ok {
		bk = book.NewBook(sym)
		e.books[sym] = bk
	}
	return bk, nil
}

func (e *Engine) recordTrade(t domain.Trade) {
	e.trades[t.Symbol] = append(e.trades[t.Symbol], t)
}

func (e *Engine) PlaceOrder(
	ctx context.Context,
	acc domain.AccountID,
	sym domain.Symbol,
	side domain.Side,
	price, quantity money.Amount,
	tif domain.TimeInForce,
) (PlaceResult, error) {
	if acc.IsEmpty() {
		return PlaceResult{}, fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	if sym.IsEmpty() {
		return PlaceResult{}, fmt.Errorf("%w: empty symbol", ErrInvalidCommand)
	}
	if !side.IsValid() {
		return PlaceResult{}, fmt.Errorf("%w: invalid side %s", ErrInvalidCommand, side)
	}
	if !tif.IsValid() {
		return PlaceResult{}, fmt.Errorf("%w: invalid tif %s", ErrInvalidCommand, tif)
	}
	if !price.IsPositive() {
		return PlaceResult{}, fmt.Errorf("%w: non-positive price %s", ErrInvalidCommand, price)
	}
	if !quantity.IsPositive() {
		return PlaceResult{}, fmt.Errorf("%w: non-positive quantity %s", ErrInvalidCommand, quantity)
	}

	reply := make(chan PlaceResult, 1)
	cmd := placeCmd{
		account:  acc,
		symbol:   sym,
		side:     side,
		price:    price,
		quantity: quantity,
		tif:      tif,
		reply:    reply,
	}
	if err := e.send(ctx, cmd); err != nil {
		return PlaceResult{}, err
	}
	select {
	case <-ctx.Done():
		return PlaceResult{}, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return PlaceResult{}, ErrEngineStopped
	case res := <-reply:
		return res, res.Err
	}
}

func (e *Engine) CancelOrder(ctx context.Context, id domain.OrderID) (CancelResult, error) {
	if id.IsEmpty() {
		return CancelResult{}, fmt.Errorf("%w: empty order id", ErrInvalidCommand)
	}
	reply := make(chan CancelResult, 1)
	cmd := cancelCmd{orderID: id, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return CancelResult{}, err
	}
	select {
	case <-ctx.Done():
		return CancelResult{}, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return CancelResult{}, ErrEngineStopped
	case res := <-reply:
		return res, res.Err
	}
}

func (e *Engine) Credit(ctx context.Context, acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if acc.IsEmpty() {
		return fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	if asset.IsEmpty() {
		return fmt.Errorf("%w: empty asset", ErrInvalidCommand)
	}
	if !amount.IsPositive() {
		return fmt.Errorf("%w: non-positive amount %s", ErrInvalidCommand, amount)
	}
	reply := make(chan error, 1)
	cmd := creditCmd{account: acc, asset: asset, amount: amount, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return ErrEngineStopped
	case err := <-reply:
		return err
	}
}

func (e *Engine) Debit(ctx context.Context, acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if acc.IsEmpty() {
		return fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	if asset.IsEmpty() {
		return fmt.Errorf("%w: empty asset", ErrInvalidCommand)
	}
	if !amount.IsPositive() {
		return fmt.Errorf("%w: non-positive amount %s", ErrInvalidCommand, amount)
	}
	reply := make(chan error, 1)
	cmd := debitCmd{account: acc, asset: asset, amount: amount, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return ErrEngineStopped
	case err := <-reply:
		return err
	}
}

func (e *Engine) Balance(ctx context.Context, acc domain.AccountID) (map[domain.Asset]account.Balance, error) {
	if acc.IsEmpty() {
		return nil, fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	reply := make(chan balanceResult, 1)
	cmd := balanceCmd{account: acc, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return nil, ErrEngineStopped
	case res := <-reply:
		return res.balances, res.err
	}
}

func (e *Engine) BookSnapshot(ctx context.Context, sym domain.Symbol, depth int) (book.Snapshot, error) {
	if sym.IsEmpty() {
		return book.Snapshot{}, fmt.Errorf("%w: empty symbol", ErrInvalidCommand)
	}
	reply := make(chan bookResult, 1)
	cmd := bookCmd{symbol: sym, depth: depth, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return book.Snapshot{}, err
	}
	select {
	case <-ctx.Done():
		return book.Snapshot{}, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return book.Snapshot{}, ErrEngineStopped
	case res := <-reply:
		return res.snapshot, res.err
	}
}

func (e *Engine) OrdersByAccount(ctx context.Context, acc domain.AccountID) ([]domain.Order, error) {
	if acc.IsEmpty() {
		return nil, fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	reply := make(chan []domain.Order, 1)
	cmd := ordersByAccountCmd{account: acc, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return nil, ErrEngineStopped
	case res := <-reply:
		return res, nil
	}
}

func (e *Engine) Trades(ctx context.Context, sym domain.Symbol, limit int) ([]domain.Trade, error) {
	if sym.IsEmpty() {
		return nil, fmt.Errorf("%w: empty symbol", ErrInvalidCommand)
	}
	reply := make(chan tradesResult, 1)
	cmd := tradesCmd{symbol: sym, limit: limit, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return nil, ErrEngineStopped
	case res := <-reply:
		return res.trades, res.err
	}
}

func (e *Engine) TradesByAccount(ctx context.Context, acc domain.AccountID, limit int) ([]domain.Trade, error) {
	if acc.IsEmpty() {
		return nil, fmt.Errorf("%w: empty account id", ErrInvalidCommand)
	}
	reply := make(chan []domain.Trade, 1)
	cmd := tradesByAccountCmd{account: acc, limit: limit, reply: reply}
	if err := e.send(ctx, cmd); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrEngineStopped, ctx.Err())
	case <-e.stopped:
		return nil, ErrEngineStopped
	case res := <-reply:
		return res, nil
	}
}

func (e *Engine) handleCredit(c creditCmd) error {
	return e.accounts.Credit(c.account, c.asset, c.amount)
}

func (e *Engine) handleDebit(c debitCmd) error {
	return e.accounts.Debit(c.account, c.asset, c.amount)
}

func (e *Engine) handleBalance(c balanceCmd) balanceResult {
	bals := e.accounts.GetAllBalances(c.account)
	return balanceResult{balances: bals}
}

func (e *Engine) handleBook(c bookCmd) bookResult {
	bk, err := e.bookFor(c.symbol)
	if err != nil {
		return bookResult{err: err}
	}
	depth := c.depth
	if depth <= 0 {
		depth = 1 << 30 // "everything"; Book.Snapshot clamps 0 to empty
	}
	return bookResult{snapshot: bk.Snapshot(depth)}
}

func (e *Engine) handleOrdersByAccount(c ordersByAccountCmd) []domain.Order {
	var out []domain.Order
	for _, bk := range e.books {
		orders := bk.OrdersByAccount(c.account)
		out = append(out, orders...)
	}
	if out == nil {
		return []domain.Order{}
	}
	return out
}

func (e *Engine) handleTrades(c tradesCmd) tradesResult {
	if _, ok := e.instruments.Lookup(c.symbol); !ok {
		return tradesResult{err: fmt.Errorf("%w: %s", ErrInstrumentNotFound, c.symbol)}
	}
	all := e.trades[c.symbol]
	return tradesResult{trades: tailCopy(all, c.limit)}
}

func (e *Engine) handleTradesByAccount(c tradesByAccountCmd) []domain.Trade {
	// map iteration order — callers sort by ExecutedAt if they need stability
	var matched []domain.Trade
	for _, trades := range e.trades {
		for _, t := range trades {
			if t.TakerAcct == c.account || t.MakerAcct == c.account {
				matched = append(matched, t)
			}
		}
	}
	if matched == nil {
		return []domain.Trade{}
	}
	return tailCopy(matched, c.limit)
}

func tailCopy(src []domain.Trade, limit int) []domain.Trade {
	if len(src) == 0 {
		return []domain.Trade{}
	}
	start := 0
	if limit > 0 && limit < len(src) {
		start = len(src) - limit
	}
	out := make([]domain.Trade, len(src)-start)
	copy(out, src[start:])
	return out
}

func isBookNotFound(err error) bool {
	return errors.Is(err, book.ErrOrderNotFound)
}
