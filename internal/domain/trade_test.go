package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/money"
)

func tradeFixtureArgs(t *testing.T) (
	TradeID, Symbol, OrderID, OrderID, AccountID, AccountID, Side, money.Amount, money.Amount, time.Time,
) {
	t.Helper()
	return "t-1", "BTC/BRL",
		"o-taker", "o-maker",
		"alice", "bob",
		SideBuy,
		mustUnits(t, 500_000),
		mustUnits(t, 1),
		time.Unix(1_700_000_000, 0).UTC()
}

func TestNewTrade_Happy(t *testing.T) {
	t.Parallel()

	id, sym, taker, maker, takerAcct, makerAcct, side, price, qty, when := tradeFixtureArgs(t)
	tr, err := NewTrade(id, sym, taker, maker, takerAcct, makerAcct, side, price, qty, when)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if tr.ID != id {
		t.Errorf("ID: got %s", tr.ID)
	}
	if tr.Symbol != sym {
		t.Errorf("Symbol: got %s", tr.Symbol)
	}
	if tr.TakerOrder != taker || tr.MakerOrder != maker {
		t.Errorf("orders: got taker=%s maker=%s", tr.TakerOrder, tr.MakerOrder)
	}
	if tr.TakerAcct != takerAcct || tr.MakerAcct != makerAcct {
		t.Errorf("accounts: got taker=%s maker=%s", tr.TakerAcct, tr.MakerAcct)
	}
	if tr.TakerSide != side {
		t.Errorf("side: got %s", tr.TakerSide)
	}
	if !tr.Price.Equal(price) {
		t.Errorf("price: got %s", tr.Price)
	}
	if !tr.Quantity.Equal(qty) {
		t.Errorf("qty: got %s", tr.Quantity)
	}
	if !tr.ExecutedAt.Equal(when) {
		t.Errorf("executedAt: got %v", tr.ExecutedAt)
	}
}

func TestNewTrade_Invalid(t *testing.T) {
	t.Parallel()

	validID, sym, taker, maker, takerAcct, makerAcct, side, price, qty, when := tradeFixtureArgs(t)
	zero := money.Amount{}
	negPrice, err := price.Neg()
	if err != nil {
		t.Fatalf("neg price: %v", err)
	}
	negQty, err := qty.Neg()
	if err != nil {
		t.Fatalf("neg qty: %v", err)
	}

	cases := []struct {
		name      string
		id        TradeID
		sym       Symbol
		taker     OrderID
		maker     OrderID
		takerAcct AccountID
		makerAcct AccountID
		side      Side
		price     money.Amount
		qty       money.Amount
		wantErr   error
	}{
		{"empty trade id", "", sym, taker, maker, takerAcct, makerAcct, side, price, qty, ErrEmptyID},
		{"empty symbol", validID, "", taker, maker, takerAcct, makerAcct, side, price, qty, ErrEmptyID},
		{"empty taker order", validID, sym, "", maker, takerAcct, makerAcct, side, price, qty, ErrEmptyID},
		{"empty maker order", validID, sym, taker, "", takerAcct, makerAcct, side, price, qty, ErrEmptyID},
		{"same taker/maker order", validID, sym, "o-same", "o-same", takerAcct, makerAcct, side, price, qty, ErrInvalidTrade},
		{"empty taker account", validID, sym, taker, maker, "", makerAcct, side, price, qty, ErrEmptyID},
		{"empty maker account", validID, sym, taker, maker, takerAcct, "", side, price, qty, ErrEmptyID},
		{"self trade (same account)", validID, sym, taker, maker, "alice", "alice", side, price, qty, ErrInvalidTrade},
		{"invalid side (unknown)", validID, sym, taker, maker, takerAcct, makerAcct, SideUnknown, price, qty, ErrInvalidSide},
		{"zero price", validID, sym, taker, maker, takerAcct, makerAcct, side, zero, qty, ErrInvalidPrice},
		{"negative price", validID, sym, taker, maker, takerAcct, makerAcct, side, negPrice, qty, ErrInvalidPrice},
		{"zero qty", validID, sym, taker, maker, takerAcct, makerAcct, side, price, zero, ErrInvalidQuantity},
		{"negative qty", validID, sym, taker, maker, takerAcct, makerAcct, side, price, negQty, ErrInvalidQuantity},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewTrade(c.id, c.sym, c.taker, c.maker,
				c.takerAcct, c.makerAcct,
				c.side, c.price, c.qty, when)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
		})
	}
}
