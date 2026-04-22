package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// TestValidation exercises the input validation guards on every sync
// wrapper. These paths short-circuit before the command ever reaches
// the actor, so they are pure-function-ish — no engine state involved.
// Running them gives coverage for the common guard clauses without
// spinning up an actor, but we do spin one up to ensure the full
// call graph is exercised.

func TestValidation_PlaceOrder_EmptyAccount(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.PlaceOrder(h.ctx, "", symbolBTCBRL,
		domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_PlaceOrder_EmptySymbol(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.PlaceOrder(h.ctx, alice, "",
		domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_PlaceOrder_InvalidSide(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.PlaceOrder(h.ctx, alice, symbolBTCBRL,
		domain.SideUnknown, mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_PlaceOrder_InvalidTIF(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.PlaceOrder(h.ctx, alice, symbolBTCBRL,
		domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceUnknown)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_PlaceOrder_NegativePrice(t *testing.T) {
	h := newTestHarness(t)
	// money.Parse cannot represent a negative with the test harness
	// helpers, so craft one via Sub.
	neg, err := mustAmount(t, "0").Sub(mustAmount(t, "1"))
	if err != nil {
		t.Fatalf("sub: %v", err)
	}
	_, err2 := h.engine.PlaceOrder(h.ctx, alice, symbolBTCBRL,
		domain.SideBuy, neg, mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err2, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err2)
	}
}

func TestValidation_PlaceOrder_ZeroQty(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.PlaceOrder(h.ctx, alice, symbolBTCBRL,
		domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "0"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_PlaceOrder_UnknownSymbol(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "1000")
	res, _ := h.engine.PlaceOrder(h.ctx, alice, domain.Symbol("UNK/NO"),
		domain.SideBuy, mustAmount(t, "10"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(res.Err, ErrInstrumentNotFound) {
		t.Errorf("expected ErrInstrumentNotFound, got %v", res.Err)
	}
}

func TestValidation_Cancel_EmptyID(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.CancelOrder(h.ctx, "")
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_Credit_Guards(t *testing.T) {
	h := newTestHarness(t)
	cases := []struct {
		name    string
		acc     domain.AccountID
		asset   domain.Asset
		amount  money.Amount
		wantErr error
	}{
		{"empty account", "", assetBRL, mustAmount(t, "1"), ErrInvalidCommand},
		{"empty asset", alice, "", mustAmount(t, "1"), ErrInvalidCommand},
		{"zero amount", alice, assetBRL, mustAmount(t, "0"), ErrInvalidCommand},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := h.engine.Credit(h.ctx, c.acc, c.asset, c.amount)
			if !errors.Is(err, c.wantErr) {
				t.Errorf("expected %v, got %v", c.wantErr, err)
			}
		})
	}
}

func TestValidation_Debit_Guards(t *testing.T) {
	h := newTestHarness(t)
	cases := []struct {
		name    string
		acc     domain.AccountID
		asset   domain.Asset
		amount  money.Amount
		wantErr error
	}{
		{"empty account", "", assetBRL, mustAmount(t, "1"), ErrInvalidCommand},
		{"empty asset", alice, "", mustAmount(t, "1"), ErrInvalidCommand},
		{"zero amount", alice, assetBRL, mustAmount(t, "0"), ErrInvalidCommand},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := h.engine.Debit(h.ctx, c.acc, c.asset, c.amount)
			if !errors.Is(err, c.wantErr) {
				t.Errorf("expected %v, got %v", c.wantErr, err)
			}
		})
	}
}

func TestValidation_Balance_EmptyAccount(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.Balance(h.ctx, "")
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_BookSnapshot_EmptySymbol(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.BookSnapshot(h.ctx, "", 10)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_OrdersByAccount_EmptyAccount(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.OrdersByAccount(h.ctx, "")
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_Trades_EmptySymbol(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.Trades(h.ctx, "", 10)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_TradesByAccount_EmptyAccount(t *testing.T) {
	h := newTestHarness(t)
	_, err := h.engine.TradesByAccount(h.ctx, "", 0)
	if !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("expected ErrInvalidCommand, got %v", err)
	}
}

func TestValidation_ContextCancellation_Place(t *testing.T) {
	// Cancel the context first, then try to place — expect ErrEngineStopped.
	accs := account.NewManager()
	insts := NewInMemoryInstruments()
	insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	e := New(accs, insts,
		WithClock(NewFixedClock(time.Now(), time.Second)),
		WithIDGen(NewSequentialIDGen("ord", "trd")),
	)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = e.Run(ctx) }()

	callCtx, callCancel := context.WithCancel(context.Background())
	callCancel() // already-cancelled context

	_, err := e.PlaceOrder(callCtx, alice, symbolBTCBRL,
		domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrEngineStopped) {
		t.Errorf("expected ErrEngineStopped, got %v", err)
	}
	cancel()
}
