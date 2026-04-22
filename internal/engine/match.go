package engine

import (
	"errors"
	"fmt"

	"github.com/cMarianno/clob/internal/book"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// handlePlace runs inside the actor. STP skips same-account makers and
// re-inserts them after matching; BUY takers get their price improvement
// released per fill.
// TODO: make STP policy configurable per order
func (e *Engine) handlePlace(c placeCmd) PlaceResult {
	inst, ok := e.instruments.Lookup(c.symbol)
	if !ok {
		return PlaceResult{Err: fmt.Errorf("%w: %s", ErrInstrumentNotFound, c.symbol)}
	}

	bk, _ := e.bookFor(c.symbol) // Lookup already passed

	reserveAsset, reserveAmount, err := reservationFor(inst, c.side, c.price, c.quantity)
	if err != nil {
		return PlaceResult{Err: err}
	}

	if c.tif == domain.TimeInForceFOK {
		if !hasFullLiquidity(bk, c.side, c.price, c.quantity, c.account) {
			now := e.clock.Now()
			rej := OrderRejected{
				Account:   c.account,
				Symbol:    c.symbol,
				Side:      c.side,
				Price:     c.price,
				Quantity:  c.quantity,
				TIF:       c.tif,
				Reason:    "FOK: insufficient crossing liquidity",
				ReasonErr: ErrInsufficientLiquidity,
				At:        now,
			}
			e.emit(rej)
			return PlaceResult{
				Status:    domain.OrderStatusRejected,
				Remaining: c.quantity,
				Err:       ErrInsufficientLiquidity,
			}
		}
	}

	if err := e.accounts.Reserve(c.account, reserveAsset, reserveAmount); err != nil {
		now := e.clock.Now()
		rej := OrderRejected{
			Account:   c.account,
			Symbol:    c.symbol,
			Side:      c.side,
			Price:     c.price,
			Quantity:  c.quantity,
			TIF:       c.tif,
			Reason:    "reserve failed",
			ReasonErr: err,
			At:        now,
		}
		e.emit(rej)
		return PlaceResult{
			Status:    domain.OrderStatusRejected,
			Remaining: c.quantity,
			Err:       err,
		}
	}

	orderID := e.idgen.NewOrderID()
	now := e.clock.Now()
	taker, err := domain.NewOrder(orderID, c.account, c.symbol, c.side, c.price, c.quantity, c.tif, now)
	if err != nil {
		// shouldn't happen — API boundary already validated
		_ = e.accounts.Release(c.account, reserveAsset, reserveAmount)
		return PlaceResult{Err: fmt.Errorf("%w: %v", ErrInvalidCommand, err)}
	}

	var (
		trades  []domain.Trade
		skipped []*domain.Order
	)
	opposite := c.side.Opposite()
	for taker.Remaining.IsPositive() {
		peek, ok := bk.Peek(opposite)
		if !ok {
			break
		}
		if !crosses(c.side, c.price, peek.Price) {
			break
		}
		if peek.Account == c.account {
			removed, rmErr := bk.RemoveTop(opposite)
			if rmErr != nil {
				return e.abortPlace(&taker, reserveAsset, trades, skipped, rmErr)
			}
			skipped = append(skipped, removed)
			continue
		}

		tradeQty := minAmount(taker.Remaining, peek.Remaining)
		tradePrice := peek.Price // maker price wins

		notionalTrade, err := money.Notional(tradePrice, tradeQty)
		if err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, fmt.Errorf("%w: settle notional", ErrOverflow))
		}

		var buyerAcct, sellerAcct domain.AccountID
		if c.side == domain.SideBuy {
			buyerAcct, sellerAcct = c.account, peek.Account
		} else {
			buyerAcct, sellerAcct = peek.Account, c.account
		}

		if err := e.accounts.Transfer(buyerAcct, sellerAcct, inst.Quote, notionalTrade); err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, fmt.Errorf("transfer quote: %w", err))
		}
		if err := e.accounts.Transfer(sellerAcct, buyerAcct, inst.Base, tradeQty); err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, fmt.Errorf("transfer base: %w", err))
		}

		// BUY taker reserved limit*qty but pays maker*qty — release the diff.
		if c.side == domain.SideBuy {
			priceDiff, diffErr := c.price.Sub(tradePrice)
			if diffErr != nil {
				return e.abortPlace(&taker, reserveAsset, trades, skipped, diffErr)
			}
			if priceDiff.IsPositive() {
				excess, exErr := money.Notional(priceDiff, tradeQty)
				if exErr != nil {
					return e.abortPlace(&taker, reserveAsset, trades, skipped, fmt.Errorf("%w: improvement", ErrOverflow))
				}
				if excess.IsPositive() {
					if err := e.accounts.Release(c.account, inst.Quote, excess); err != nil {
						return e.abortPlace(&taker, reserveAsset, trades, skipped, fmt.Errorf("release improvement: %w", err))
					}
				}
			}
		}

		// mutate state AFTER settlement so a settle failure aborts cleanly
		if err := taker.Fill(tradeQty); err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, err)
		}
		if err := bk.ReduceTop(opposite, tradeQty); err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, err)
		}

		tradeID := e.idgen.NewTradeID()
		executedAt := e.clock.Now()
		trade, err := domain.NewTrade(
			tradeID,
			c.symbol,
			taker.ID,
			peek.ID,
			taker.Account,
			peek.Account,
			c.side,
			tradePrice,
			tradeQty,
			executedAt,
		)
		if err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, skipped, err)
		}
		trades = append(trades, trade)
		e.recordTrade(trade)
		e.emit(TradeExecuted{Trade: trade})
	}

	for _, s := range skipped {
		if err := bk.Add(s); err != nil {
			return e.abortPlace(&taker, reserveAsset, trades, nil, err)
		}
	}

	// Resting a GTC remainder after skipping same-account makers would cross the book on ourselves.
	stpBlockedRest := c.tif == domain.TimeInForceGTC && len(skipped) > 0 && taker.Remaining.IsPositive()

	if taker.Remaining.IsPositive() {
		effTIF := c.tif
		if stpBlockedRest {
			effTIF = domain.TimeInForceIOC
		}
		switch effTIF {
		case domain.TimeInForceGTC:
			if err := bk.Add(&taker); err != nil {
				return e.abortPlace(&taker, reserveAsset, trades, nil, err)
			}
		case domain.TimeInForceIOC:
			unreserved, err := unreservedAt(c.side, c.price, taker.Remaining)
			if err != nil {
				return e.abortPlace(&taker, reserveAsset, trades, nil, err)
			}
			if unreserved.IsPositive() {
				if err := e.accounts.Release(c.account, reserveAsset, unreserved); err != nil {
					return e.abortPlace(&taker, reserveAsset, trades, nil, err)
				}
			}
			if err := taker.Cancel(); err != nil {
				return e.abortPlace(&taker, reserveAsset, trades, nil, err)
			}
		case domain.TimeInForceFOK:
			// unreachable: pre-check guaranteed full fill under the actor lock
			_ = e.accounts.Release(c.account, reserveAsset, reserveAmount)
			return PlaceResult{
				OrderID:   taker.ID,
				Status:    domain.OrderStatusRejected,
				Remaining: taker.Remaining,
				Trades:    trades,
				Err:       fmt.Errorf("%w: FOK pre-check invariant violated", ErrInsufficientLiquidity),
			}
		}
	}

	e.emit(OrderPlaced{
		OrderID:   taker.ID,
		Account:   taker.Account,
		Symbol:    taker.Symbol,
		Side:      taker.Side,
		Price:     taker.Price,
		Quantity:  taker.Quantity,
		Remaining: taker.Remaining,
		Status:    taker.Status,
		TIF:       taker.TIF,
		Trades:    trades,
		At:        e.clock.Now(),
	})

	return PlaceResult{
		OrderID:   taker.ID,
		Status:    taker.Status,
		Remaining: taker.Remaining,
		Trades:    trades,
	}
}

// abortPlace best-efforts a rollback after a mid-match failure; unreachable
// under correct invariants, surfaces bugs as errors instead of panics.
func (e *Engine) abortPlace(
	taker *domain.Order,
	reserveAsset domain.Asset,
	trades []domain.Trade,
	skipped []*domain.Order,
	cause error,
) PlaceResult {
	if taker != nil && taker.Remaining.IsPositive() {
		unreserved, err := unreservedAt(taker.Side, taker.Price, taker.Remaining)
		if err == nil && unreserved.IsPositive() {
			_ = e.accounts.Release(taker.Account, reserveAsset, unreserved)
		}
	}
	for _, s := range skipped {
		if bk, ok := e.books[s.Symbol]; ok {
			_ = bk.Add(s)
		}
	}
	status := domain.OrderStatusRejected
	if taker != nil && len(trades) > 0 {
		status = taker.Status
	}
	var id domain.OrderID
	var remaining money.Amount
	if taker != nil {
		id = taker.ID
		remaining = taker.Remaining
	}
	return PlaceResult{
		OrderID:   id,
		Status:    status,
		Remaining: remaining,
		Trades:    trades,
		Err:       cause,
	}
}

func (e *Engine) handleCancel(c cancelCmd) CancelResult {
	// no orderID->symbol index; scan books (O(instruments), fine at CLI scale)
	var (
		bk       *book.Book
		ord      *domain.Order
		foundErr error
	)
	for _, b := range e.books {
		cancelled, err := b.Cancel(c.orderID)
		if err == nil {
			bk = b
			ord = cancelled
			break
		}
		if !isBookNotFound(err) {
			foundErr = err
			break
		}
	}
	if foundErr != nil {
		return CancelResult{Err: foundErr}
	}
	if ord == nil {
		return CancelResult{Err: fmt.Errorf("%w: id=%s", ErrOrderNotFound, c.orderID)}
	}

	inst, ok := e.instruments.Lookup(ord.Symbol)
	if !ok {
		return CancelResult{Err: fmt.Errorf("%w: %s", ErrInstrumentNotFound, ord.Symbol)}
	}

	// partial fills leave less reserved — size release against Remaining
	releaseAsset, releaseAmount, err := reservationFor(inst, ord.Side, ord.Price, ord.Remaining)
	if err != nil {
		return CancelResult{Err: err}
	}

	if releaseAmount.IsPositive() {
		if err := e.accounts.Release(ord.Account, releaseAsset, releaseAmount); err != nil {
			// rollback the book state
			if addErr := bk.Add(ord); addErr != nil {
				return CancelResult{Err: fmt.Errorf("cancel release %v; rollback failed: %w", err, addErr)}
			}
			return CancelResult{Err: fmt.Errorf("cancel release: %w", err)}
		}
	}

	if err := ord.Cancel(); err != nil {
		return CancelResult{Err: err}
	}

	now := e.clock.Now()
	e.emit(OrderCanceled{
		OrderID:   ord.ID,
		Account:   ord.Account,
		Symbol:    ord.Symbol,
		Side:      ord.Side,
		Price:     ord.Price,
		Remaining: ord.Remaining,
		At:        now,
	})

	return CancelResult{
		Order:    *ord,
		Asset:    releaseAsset,
		Released: releaseAmount,
	}
}

func crosses(takerSide domain.Side, takerLimit, makerPrice money.Amount) bool {
	switch takerSide {
	case domain.SideBuy:
		return takerLimit.Cmp(makerPrice) >= 0
	case domain.SideSell:
		return takerLimit.Cmp(makerPrice) <= 0
	default:
		return false
	}
}

// reservationFor returns the asset and amount to reserve: BUY=P*Q quote, SELL=Q base.
func reservationFor(
	inst domain.Instrument,
	side domain.Side,
	price, qty money.Amount,
) (domain.Asset, money.Amount, error) {
	switch side {
	case domain.SideBuy:
		notional, err := money.Notional(price, qty)
		if err != nil {
			return "", money.Amount{}, fmt.Errorf("%w: reserve notional", ErrOverflow)
		}
		if !notional.IsPositive() {
			// defensive — API already rejects zero price/qty
			return "", money.Amount{}, fmt.Errorf("%w: zero notional", ErrInvalidCommand)
		}
		return inst.Quote, notional, nil
	case domain.SideSell:
		return inst.Base, qty, nil
	default:
		return "", money.Amount{}, fmt.Errorf("%w: side=%s", ErrInvalidCommand, side)
	}
}

func unreservedAt(side domain.Side, price, remaining money.Amount) (money.Amount, error) {
	switch side {
	case domain.SideBuy:
		return money.Notional(price, remaining)
	case domain.SideSell:
		return remaining, nil
	default:
		return money.Amount{}, fmt.Errorf("%w: side=%s", ErrInvalidCommand, side)
	}
}

func minAmount(a, b money.Amount) money.Amount {
	if a.Cmp(b) <= 0 {
		return a
	}
	return b
}

var _ = errors.New // keep import if no wrapping branch fires
