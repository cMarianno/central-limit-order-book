package engine

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// TestInvariants_RandomOps runs a fixed-seed random walk over Credit,
// Place and Cancel and verifies, at the end of each step, that the
// ledger preserves the engine's invariants:
//
//  1. Conservation of supply: the sum of every account's Total across
//     every asset equals the sum of Credits minus Debits (the external
//     mint/burn) for that asset. Matching moves balances between
//     accounts but never creates or destroys them.
//
//  2. No negative balances anywhere.
//
//  3. For every resting order: the reservation on its account is at
//     least enough to cover its obligation (quote notional for a
//     buy, base quantity for a sell).
//
//  4. Every executed Trade has distinct taker and maker accounts
//     (STP must never emit a self-trade).
//
// A failure here is almost always a bug somewhere in match.go or in
// the coupling between book and account.
func TestInvariants_RandomOps(t *testing.T) {
	const (
		accounts = 5
		ops      = 200
		seed     = int64(42)
	)
	h := newTestHarness(t)

	rng := rand.New(rand.NewSource(seed))
	accountIDs := make([]domain.AccountID, accounts)
	for i := range accountIDs {
		accountIDs[i] = domain.AccountID(fmt.Sprintf("acc-%d", i))
	}

	// Track external mint/burn per asset for the conservation check.
	mint := map[domain.Asset]money.Amount{
		assetBTC: {},
		assetBRL: {},
	}

	activeOrders := make(map[domain.OrderID]struct{})

	for step := 0; step < ops; step++ {
		op := rng.Intn(10) // 5 credit, 3 place, 2 cancel (weighted)
		acc := accountIDs[rng.Intn(accounts)]

		switch {
		case op < 4:
			// Credit random asset in a small amount.
			asset := assetBRL
			raw := fmt.Sprintf("%d", 100000+rng.Intn(500000))
			if rng.Intn(2) == 0 {
				asset = assetBTC
				raw = fmt.Sprintf("%d.%02d", rng.Intn(5)+1, rng.Intn(100))
			}
			amt := mustAmount(t, raw)
			if err := h.engine.Credit(h.ctx, acc, asset, amt); err != nil {
				t.Fatalf("step %d credit: %v", step, err)
			}
			sum, err := mint[asset].Add(amt)
			if err != nil {
				t.Fatalf("mint overflow at step %d: %v", step, err)
			}
			mint[asset] = sum
		case op < 7:
			// Place.
			side := domain.SideBuy
			if rng.Intn(2) == 0 {
				side = domain.SideSell
			}
			price := mustAmount(t, fmt.Sprintf("%d", 480000+rng.Intn(40000)))
			qty := mustAmount(t, fmt.Sprintf("0.%02d", 1+rng.Intn(20)))
			res, err := h.engine.PlaceOrder(h.ctx, acc, symbolBTCBRL, side, price, qty, domain.TimeInForceGTC)
			if err != nil && !isBenignPlaceErr(err) {
				t.Fatalf("step %d place: %v", step, err)
			}
			if res.Err == nil && res.Status != domain.OrderStatusFilled &&
				res.Status != domain.OrderStatusCanceled &&
				res.Status != domain.OrderStatusRejected {
				activeOrders[res.OrderID] = struct{}{}
			}
		default:
			// Cancel an arbitrary active order.
			if len(activeOrders) == 0 {
				continue
			}
			var pick domain.OrderID
			for id := range activeOrders {
				pick = id
				break
			}
			delete(activeOrders, pick)
			_, _ = h.engine.CancelOrder(h.ctx, pick)
		}

		// Invariants check after every op.
		assertConservation(t, step, h, accountIDs, mint)
		assertNoNegative(t, step, h, accountIDs)
		assertBookInvariants(t, step, h)
	}

	// Final: any resting order must have its reservation still in
	// place.
	for _, acc := range accountIDs {
		orders, err := h.engine.OrdersByAccount(h.ctx, acc)
		if err != nil {
			t.Fatalf("OrdersByAccount: %v", err)
		}
		bals, err := h.engine.Balance(h.ctx, acc)
		if err != nil {
			t.Fatalf("Balance: %v", err)
		}
		// Aggregate obligations by asset.
		expected := map[domain.Asset]money.Amount{}
		for _, ord := range orders {
			asset, amt, err := reservationFor(
				domain.Instrument{Symbol: ord.Symbol, Base: assetBTC, Quote: assetBRL},
				ord.Side, ord.Price, ord.Remaining)
			if err != nil {
				t.Fatalf("reservationFor failed on order %s: %v", ord.ID, err)
			}
			current := expected[asset]
			sum, err := current.Add(amt)
			if err != nil {
				t.Fatalf("reservation sum overflow: %v", err)
			}
			expected[asset] = sum
		}
		for asset, expAmt := range expected {
			got := bals[asset]
			if got.Reserved.Cmp(expAmt) < 0 {
				t.Errorf("final: account %s asset %s reserved=%s obligations=%s",
					acc, asset, got.Reserved, expAmt)
			}
		}
	}

	// Trades sanity: no self-trade.
	trades, err := h.engine.Trades(h.ctx, symbolBTCBRL, 0)
	if err != nil {
		t.Fatalf("Trades: %v", err)
	}
	for _, tr := range trades {
		if tr.TakerAcct == tr.MakerAcct {
			t.Errorf("self-trade recorded: %+v", tr)
		}
	}
}

// isBenignPlaceErr reports whether err is one of the engine-surface
// failures that can legitimately arise from a random walk (for
// example, a self-trade-only book that rejects a FOK). True random-
// walk noise vs. an actual engine bug.
func isBenignPlaceErr(err error) bool {
	return errors.Is(err, account.ErrInsufficientAvailable) ||
		errors.Is(err, account.ErrAccountNotFound) ||
		errors.Is(err, account.ErrAssetNotFound) ||
		errors.Is(err, ErrInsufficientLiquidity) ||
		errors.Is(err, ErrOverflow)
}

func assertConservation(
	t *testing.T,
	step int,
	h *testHarness,
	accounts []domain.AccountID,
	mint map[domain.Asset]money.Amount,
) {
	t.Helper()
	totals := map[domain.Asset]money.Amount{}
	for _, acc := range accounts {
		bals, err := h.engine.Balance(h.ctx, acc)
		if err != nil {
			t.Fatalf("step %d balance: %v", step, err)
		}
		for asset, b := range bals {
			sum, err := totals[asset].Add(b.Total)
			if err != nil {
				t.Fatalf("step %d totals overflow: %v", step, err)
			}
			totals[asset] = sum
		}
	}
	for asset, minted := range mint {
		observed := totals[asset]
		if !observed.Equal(minted) {
			t.Errorf("step %d: conservation broken for %s: minted=%s observed=%s",
				step, asset, minted, observed)
		}
	}
}

func assertNoNegative(
	t *testing.T,
	step int,
	h *testHarness,
	accounts []domain.AccountID,
) {
	t.Helper()
	for _, acc := range accounts {
		bals, err := h.engine.Balance(h.ctx, acc)
		if err != nil {
			t.Fatalf("step %d balance: %v", step, err)
		}
		for asset, b := range bals {
			if b.Available.IsNegative() || b.Reserved.IsNegative() || b.Total.IsNegative() {
				t.Errorf("step %d: negative balance %s/%s: %+v", step, acc, asset, b)
			}
			if err := b.Validate(); err != nil {
				t.Errorf("step %d: invalid balance %s/%s: %v", step, acc, asset, err)
			}
		}
	}
}

func assertBookInvariants(t *testing.T, step int, h *testHarness) {
	t.Helper()
	snap, err := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if err != nil {
		t.Fatalf("step %d snapshot: %v", step, err)
	}
	// Bids strictly descending.
	for i := 1; i < len(snap.Bids); i++ {
		if snap.Bids[i-1].Price.Cmp(snap.Bids[i].Price) <= 0 {
			t.Errorf("step %d: bids not strictly descending at %d: %s vs %s",
				step, i, snap.Bids[i-1].Price, snap.Bids[i].Price)
		}
	}
	// Asks strictly ascending.
	for i := 1; i < len(snap.Asks); i++ {
		if snap.Asks[i-1].Price.Cmp(snap.Asks[i].Price) >= 0 {
			t.Errorf("step %d: asks not strictly ascending at %d: %s vs %s",
				step, i, snap.Asks[i-1].Price, snap.Asks[i].Price)
		}
	}
	// Book not crossed.
	if len(snap.Bids) > 0 && len(snap.Asks) > 0 {
		if snap.Bids[0].Price.Cmp(snap.Asks[0].Price) >= 0 {
			t.Errorf("step %d: crossed book bid=%s ask=%s",
				step, snap.Bids[0].Price, snap.Asks[0].Price)
		}
	}
}
