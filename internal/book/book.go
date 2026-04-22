package book

import (
	"container/list"
	"fmt"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

type orderLocator struct {
	element *list.Element
	level   *priceLevel
	side    *side
}

// Book is not safe for concurrent use; the engine's actor serializes access.
type Book struct {
	symbol domain.Symbol
	bids   *side
	asks   *side
	index  map[domain.OrderID]*orderLocator
}

func NewBook(symbol domain.Symbol) *Book {
	return &Book{
		symbol: symbol,
		bids:   newSide(maxHeap),
		asks:   newSide(minHeap),
		index:  make(map[domain.OrderID]*orderLocator),
	}
}

func (b *Book) Symbol() domain.Symbol { return b.symbol }
func (b *Book) Len() int              { return len(b.index) }

func (b *Book) Add(ord *domain.Order) error {
	if ord == nil {
		return fmt.Errorf("%w: nil order", ErrInvalidOrder)
	}
	if ord.Symbol != b.symbol {
		return fmt.Errorf("%w: book=%s order=%s", ErrSymbolMismatch, b.symbol, ord.Symbol)
	}
	if !ord.IsActive() {
		return fmt.Errorf("%w: status=%s", ErrInvalidOrder, ord.Status)
	}
	if !ord.Remaining.IsPositive() {
		return fmt.Errorf("%w: remaining=%s", ErrInvalidOrder, ord.Remaining)
	}
	if !ord.Price.IsPositive() {
		return fmt.Errorf("%w: price=%s", ErrInvalidOrder, ord.Price)
	}
	if !ord.Side.IsValid() {
		return fmt.Errorf("%w: %s", ErrInvalidSide, ord.Side)
	}
	if _, exists := b.index[ord.ID]; exists {
		return fmt.Errorf("%w: id=%s", ErrDuplicateOrder, ord.ID)
	}

	s := b.sideFor(ord.Side)
	lvl := s.levelAt(ord.Price)
	el, err := lvl.push(ord)
	if err != nil {
		if lvl.isEmpty() {
			delete(s.levels, lvl.price)
		}
		return err
	}
	b.index[ord.ID] = &orderLocator{element: el, level: lvl, side: s}
	return nil
}

func (b *Book) Cancel(id domain.OrderID) (*domain.Order, error) {
	loc, ok := b.index[id]
	if !ok {
		return nil, fmt.Errorf("%w: id=%s", ErrOrderNotFound, id)
	}
	ord := loc.element.Value.(*domain.Order)
	if err := loc.level.remove(loc.element); err != nil {
		return nil, err
	}
	delete(b.index, id)
	if loc.level.isEmpty() {
		loc.side.removeLevel(loc.level)
	}
	return ord, nil
}

func (b *Book) BestBid() (price, aggQty money.Amount, ok bool) {
	lvl := b.bids.top()
	if lvl == nil {
		return money.Amount{}, money.Amount{}, false
	}
	return lvl.price, lvl.aggQty, true
}

func (b *Book) BestAsk() (price, aggQty money.Amount, ok bool) {
	lvl := b.asks.top()
	if lvl == nil {
		return money.Amount{}, money.Amount{}, false
	}
	return lvl.price, lvl.aggQty, true
}

// Peek returns the FIFO head of sd; aliases book storage, mutate via ReduceTop.
func (b *Book) Peek(sd domain.Side) (*domain.Order, bool) {
	s, err := b.sideForChecked(sd)
	if err != nil {
		return nil, false
	}
	lvl := s.top()
	if lvl == nil {
		return nil, false
	}
	return lvl.head(), true
}

// ReduceTop applies Fill(delta) on the FIFO head and evicts if zeroed.
func (b *Book) ReduceTop(sd domain.Side, delta money.Amount) error {
	s, err := b.sideForChecked(sd)
	if err != nil {
		return err
	}
	lvl := s.top()
	if lvl == nil {
		return fmt.Errorf("%w: side=%s", ErrBookEmpty, sd)
	}
	head := lvl.head()
	if head == nil {
		return fmt.Errorf("%w: side=%s (top level empty)", ErrBookEmpty, sd)
	}
	if err := head.Fill(delta); err != nil {
		return err
	}
	if err := lvl.reduceHead(delta); err != nil {
		return err
	}
	if head.Remaining.IsZero() {
		b.unlinkTop(s, lvl)
	}
	return nil
}

// RemoveTop unlinks the FIFO head without mutating Remaining/Status.
func (b *Book) RemoveTop(sd domain.Side) (*domain.Order, error) {
	s, err := b.sideForChecked(sd)
	if err != nil {
		return nil, err
	}
	lvl := s.top()
	if lvl == nil {
		return nil, fmt.Errorf("%w: side=%s", ErrBookEmpty, sd)
	}
	head := lvl.head()
	if head == nil {
		return nil, fmt.Errorf("%w: side=%s (top level empty)", ErrBookEmpty, sd)
	}
	b.unlinkTop(s, lvl)
	return head, nil
}

// OrdersByAccount is O(n) — no per-account index; CLI queries are rare.
func (b *Book) OrdersByAccount(acc domain.AccountID) []domain.Order {
	out := make([]domain.Order, 0)
	for _, s := range []*side{b.bids, b.asks} {
		for _, lvl := range s.levels {
			if lvl.dead {
				continue
			}
			for el := lvl.orders.Front(); el != nil; el = el.Next() {
				ord := el.Value.(*domain.Order)
				if ord.Account == acc {
					out = append(out, *ord)
				}
			}
		}
	}
	return out
}

func (b *Book) sideFor(sd domain.Side) *side {
	if sd == domain.SideBuy {
		return b.bids
	}
	return b.asks
}

func (b *Book) sideForChecked(sd domain.Side) (*side, error) {
	switch sd {
	case domain.SideBuy:
		return b.bids, nil
	case domain.SideSell:
		return b.asks, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrInvalidSide, sd)
	}
}

func (b *Book) unlinkTop(s *side, lvl *priceLevel) {
	el := lvl.headElement()
	if el == nil {
		return
	}
	ord := el.Value.(*domain.Order)
	_ = lvl.remove(el)
	delete(b.index, ord.ID)
	if lvl.isEmpty() {
		s.removeLevel(lvl)
	}
}
