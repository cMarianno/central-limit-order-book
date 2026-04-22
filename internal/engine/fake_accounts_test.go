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

// fakeAccounts wraps a real *account.Manager and lets tests inject
// failures at specific operations. Used to exercise defensive code
// paths (abortPlace) that are otherwise unreachable because the real
// Manager preserves invariants perfectly.
type fakeAccounts struct {
	inner *account.Manager

	// When non-nil, these functions run before the delegated call
	// and can short-circuit with an error.
	beforeReserve  func(domain.AccountID, domain.Asset, money.Amount) error
	beforeTransfer func(from, to domain.AccountID, asset domain.Asset, amount money.Amount) error
	beforeRelease  func(domain.AccountID, domain.Asset, money.Amount) error
}

func (f *fakeAccounts) Credit(acc domain.AccountID, asset domain.Asset, a money.Amount) error {
	return f.inner.Credit(acc, asset, a)
}
func (f *fakeAccounts) Debit(acc domain.AccountID, asset domain.Asset, a money.Amount) error {
	return f.inner.Debit(acc, asset, a)
}
func (f *fakeAccounts) Reserve(acc domain.AccountID, asset domain.Asset, a money.Amount) error {
	if f.beforeReserve != nil {
		if err := f.beforeReserve(acc, asset, a); err != nil {
			return err
		}
	}
	return f.inner.Reserve(acc, asset, a)
}
func (f *fakeAccounts) Release(acc domain.AccountID, asset domain.Asset, a money.Amount) error {
	if f.beforeRelease != nil {
		if err := f.beforeRelease(acc, asset, a); err != nil {
			return err
		}
	}
	return f.inner.Release(acc, asset, a)
}
func (f *fakeAccounts) Transfer(from, to domain.AccountID, asset domain.Asset, a money.Amount) error {
	if f.beforeTransfer != nil {
		if err := f.beforeTransfer(from, to, asset, a); err != nil {
			return err
		}
	}
	return f.inner.Transfer(from, to, asset, a)
}
func (f *fakeAccounts) GetBalance(acc domain.AccountID, asset domain.Asset) (account.Balance, error) {
	return f.inner.GetBalance(acc, asset)
}
func (f *fakeAccounts) GetAllBalances(acc domain.AccountID) map[domain.Asset]account.Balance {
	return f.inner.GetAllBalances(acc)
}

var errForcedTransfer = errors.New("forced transfer failure")

// newFakeHarness mirrors newTestHarness but wraps the account manager
// in a fakeAccounts so tests can inject failures.
func newFakeHarness(t *testing.T) (*Engine, *fakeAccounts, context.Context, context.CancelFunc) {
	t.Helper()
	mgr := account.NewManager()
	fake := &fakeAccounts{inner: mgr}
	insts := NewInMemoryInstruments()
	insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	e := New(fake, insts,
		WithClock(NewFixedClock(time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC), time.Second)),
		WithIDGen(NewSequentialIDGen("ord", "trd")),
	)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = e.Run(ctx) }()
	t.Cleanup(cancel)
	// Drain events so buffer never fills.
	go func() {
		for range e.Events() {
		}
	}()
	return e, fake, ctx, cancel
}

func TestAbortPlace_TransferFailsMidMatch(t *testing.T) {
	e, fake, ctx, _ := newFakeHarness(t)

	// Seed balances: Bob sells 1 BTC at 500k; Alice has 500k BRL.
	if err := fake.inner.Credit(bob, assetBTC, mustAmount(t, "1")); err != nil {
		t.Fatalf("credit: %v", err)
	}
	if err := fake.inner.Credit(alice, assetBRL, mustAmount(t, "500000")); err != nil {
		t.Fatalf("credit: %v", err)
	}
	_, err := e.PlaceOrder(ctx, bob, symbolBTCBRL, domain.SideSell,
		mustAmount(t, "500000"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if err != nil {
		t.Fatalf("sell: %v", err)
	}

	// Force the next transfer to fail. Alice's BUY should fail mid-
	// match; the engine must not panic and must return an error.
	fake.beforeTransfer = func(from, to domain.AccountID, asset domain.Asset, a money.Amount) error {
		// Fail only the first transfer (quote leg). Subsequent
		// attempts go through unchanged.
		fake.beforeTransfer = nil
		return errForcedTransfer
	}
	res, err := e.PlaceOrder(ctx, alice, symbolBTCBRL, domain.SideBuy,
		mustAmount(t, "500000"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if err == nil {
		t.Fatalf("expected error, got nil; res=%+v", res)
	}
	if !errors.Is(err, errForcedTransfer) {
		t.Errorf("expected errForcedTransfer, got %v", err)
	}
	if res.Status != domain.OrderStatusRejected {
		t.Errorf("expected Rejected, got %s", res.Status)
	}
}
