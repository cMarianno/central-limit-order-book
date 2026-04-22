package account

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sync"
	"testing"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

const (
	accA = domain.AccountID("acc-A")
	accB = domain.AccountID("acc-B")
	accC = domain.AccountID("acc-C")
	btc  = domain.Asset("BTC")
	brl  = domain.Asset("BRL")
	usd  = domain.Asset("USD")
)

// assertInvariants walks every (account, asset) cell and checks the class
// invariant: Total == Available + Reserved, no component negative. It
// pokes the Manager through the public API (GetAllBalances) on purpose
// so the test exercises the same read path production callers use.
func assertInvariants(t *testing.T, m *Manager) {
	t.Helper()
	m.mu.RLock()
	accounts := make([]domain.AccountID, 0, len(m.balances))
	for acc := range m.balances {
		accounts = append(accounts, acc)
	}
	m.mu.RUnlock()

	for _, acc := range accounts {
		for asset, bal := range m.GetAllBalances(acc) {
			if err := bal.Validate(); err != nil {
				t.Fatalf("invariant violated at account=%s asset=%s: %v (bal=%+v)",
					acc, asset, err, bal)
			}
		}
	}
}

func mustCredit(t *testing.T, m *Manager, acc domain.AccountID, asset domain.Asset, raw int64) {
	t.Helper()
	if err := m.Credit(acc, asset, money.FromRaw(raw)); err != nil {
		t.Fatalf("Credit(%s,%s,%d) err: %v", acc, asset, raw, err)
	}
}

func mustReserve(t *testing.T, m *Manager, acc domain.AccountID, asset domain.Asset, raw int64) {
	t.Helper()
	if err := m.Reserve(acc, asset, money.FromRaw(raw)); err != nil {
		t.Fatalf("Reserve(%s,%s,%d) err: %v", acc, asset, raw, err)
	}
}

func getBal(t *testing.T, m *Manager, acc domain.AccountID, asset domain.Asset) Balance {
	t.Helper()
	b, err := m.GetBalance(acc, asset)
	if err != nil {
		t.Fatalf("GetBalance(%s,%s) err: %v", acc, asset, err)
	}
	return b
}

// --- Credit ----------------------------------------------------------------

func TestManager_Credit(t *testing.T) {
	t.Parallel()

	t.Run("auto_creates_account_and_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		if err := m.Credit(accA, btc, money.FromRaw(100)); err != nil {
			t.Fatalf("Credit err: %v", err)
		}
		bal := getBal(t, m, accA, btc)
		if bal.Available.Raw() != 100 || bal.Total.Raw() != 100 || bal.Reserved.Raw() != 0 {
			t.Fatalf("unexpected balance: %+v", bal)
		}
		assertInvariants(t, m)
	})

	t.Run("accumulates", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		mustCredit(t, m, accA, btc, 25)
		mustCredit(t, m, accA, btc, 5)
		bal := getBal(t, m, accA, btc)
		if bal.Available.Raw() != 40 || bal.Total.Raw() != 40 {
			t.Fatalf("unexpected balance: %+v", bal)
		}
		assertInvariants(t, m)
	})

	t.Run("independent_assets", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		mustCredit(t, m, accA, brl, 500)
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 10 {
			t.Fatalf("BTC wrong: %+v", b)
		}
		if b := getBal(t, m, accA, brl); b.Available.Raw() != 500 {
			t.Fatalf("BRL wrong: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_zero_and_negative", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		cases := []int64{0, -1, -1_000}
		for _, raw := range cases {
			err := m.Credit(accA, btc, money.FromRaw(raw))
			if !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("Credit(%d) want ErrInvalidAmount, got %v", raw, err)
			}
		}
		// No accidental row creation on invalid input.
		if got := m.GetAllBalances(accA); len(got) != 0 {
			t.Fatalf("invalid Credit must not create rows, got %+v", got)
		}
	})
}

// --- Debit -----------------------------------------------------------------

func TestManager_Debit(t *testing.T) {
	t.Parallel()

	t.Run("happy_path", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		if err := m.Debit(accA, btc, money.FromRaw(30)); err != nil {
			t.Fatalf("Debit err: %v", err)
		}
		bal := getBal(t, m, accA, btc)
		if bal.Available.Raw() != 70 || bal.Total.Raw() != 70 {
			t.Fatalf("unexpected balance: %+v", bal)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_unknown_account", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		err := m.Debit(accA, btc, money.FromRaw(1))
		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("want ErrAccountNotFound, got %v", err)
		}
	})

	t.Run("rejects_unknown_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		err := m.Debit(accA, brl, money.FromRaw(1))
		if !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("want ErrAssetNotFound, got %v", err)
		}
	})

	t.Run("rejects_insufficient", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		err := m.Debit(accA, btc, money.FromRaw(11))
		if !errors.Is(err, ErrInsufficientAvailable) {
			t.Fatalf("want ErrInsufficientAvailable, got %v", err)
		}
		// Original balance untouched.
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 10 {
			t.Fatalf("balance mutated on failed debit: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_zero_and_negative", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		for _, raw := range []int64{0, -1} {
			err := m.Debit(accA, btc, money.FromRaw(raw))
			if !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("Debit(%d) want ErrInvalidAmount, got %v", raw, err)
			}
		}
	})

	t.Run("ignores_reserved", func(t *testing.T) {
		t.Parallel()
		// Available=10, Reserved=100. Debit 11 must fail even though
		// Total=110 — Debit only looks at Available.
		m := NewManager()
		mustCredit(t, m, accA, btc, 110)
		mustReserve(t, m, accA, btc, 100)
		err := m.Debit(accA, btc, money.FromRaw(11))
		if !errors.Is(err, ErrInsufficientAvailable) {
			t.Fatalf("want ErrInsufficientAvailable, got %v", err)
		}
		assertInvariants(t, m)
	})
}

// --- Reserve ---------------------------------------------------------------

func TestManager_Reserve(t *testing.T) {
	t.Parallel()

	t.Run("happy_path_moves_available_to_reserved", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		if err := m.Reserve(accA, btc, money.FromRaw(30)); err != nil {
			t.Fatalf("Reserve err: %v", err)
		}
		bal := getBal(t, m, accA, btc)
		if bal.Available.Raw() != 70 || bal.Reserved.Raw() != 30 || bal.Total.Raw() != 100 {
			t.Fatalf("unexpected balance: %+v", bal)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_insufficient", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		err := m.Reserve(accA, btc, money.FromRaw(11))
		if !errors.Is(err, ErrInsufficientAvailable) {
			t.Fatalf("want ErrInsufficientAvailable, got %v", err)
		}
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 10 || b.Reserved.Raw() != 0 {
			t.Fatalf("balance mutated on failed reserve: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_unknown_account", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		err := m.Reserve(accA, btc, money.FromRaw(1))
		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("want ErrAccountNotFound, got %v", err)
		}
	})

	t.Run("rejects_unknown_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		err := m.Reserve(accA, brl, money.FromRaw(1))
		if !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("want ErrAssetNotFound, got %v", err)
		}
	})

	t.Run("rejects_zero_and_negative", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		for _, raw := range []int64{0, -1} {
			err := m.Reserve(accA, btc, money.FromRaw(raw))
			if !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("Reserve(%d) want ErrInvalidAmount, got %v", raw, err)
			}
		}
	})
}

// --- Release ---------------------------------------------------------------

func TestManager_Release(t *testing.T) {
	t.Parallel()

	t.Run("happy_path_moves_reserved_to_available", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 80)
		if err := m.Release(accA, btc, money.FromRaw(30)); err != nil {
			t.Fatalf("Release err: %v", err)
		}
		bal := getBal(t, m, accA, btc)
		if bal.Available.Raw() != 50 || bal.Reserved.Raw() != 50 || bal.Total.Raw() != 100 {
			t.Fatalf("unexpected balance: %+v", bal)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_insufficient_reserved", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 30)
		err := m.Release(accA, btc, money.FromRaw(31))
		if !errors.Is(err, ErrInsufficientReserved) {
			t.Fatalf("want ErrInsufficientReserved, got %v", err)
		}
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 70 || b.Reserved.Raw() != 30 {
			t.Fatalf("balance mutated on failed release: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_unknown_account", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		err := m.Release(accA, btc, money.FromRaw(1))
		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("want ErrAccountNotFound, got %v", err)
		}
	})

	t.Run("rejects_unknown_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		err := m.Release(accA, brl, money.FromRaw(1))
		if !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("want ErrAssetNotFound, got %v", err)
		}
	})

	t.Run("rejects_zero_and_negative", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		for _, raw := range []int64{0, -1} {
			err := m.Release(accA, btc, money.FromRaw(raw))
			if !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("Release(%d) want ErrInvalidAmount, got %v", raw, err)
			}
		}
	})
}

// --- Transfer --------------------------------------------------------------

func TestManager_Transfer(t *testing.T) {
	t.Parallel()

	t.Run("happy_path", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 40)
		mustCredit(t, m, accB, btc, 5)

		if err := m.Transfer(accA, accB, btc, money.FromRaw(40)); err != nil {
			t.Fatalf("Transfer err: %v", err)
		}

		a := getBal(t, m, accA, btc)
		b := getBal(t, m, accB, btc)
		if a.Available.Raw() != 60 || a.Reserved.Raw() != 0 || a.Total.Raw() != 60 {
			t.Fatalf("A: %+v", a)
		}
		if b.Available.Raw() != 45 || b.Reserved.Raw() != 0 || b.Total.Raw() != 45 {
			t.Fatalf("B: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("auto_creates_destination_asset_row", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 40)
		// accB has never seen BTC.
		if err := m.Transfer(accA, accB, btc, money.FromRaw(40)); err != nil {
			t.Fatalf("Transfer err: %v", err)
		}
		b := getBal(t, m, accB, btc)
		if b.Available.Raw() != 40 {
			t.Fatalf("destination row not created properly: %+v", b)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_unknown_source_account", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accB, btc, 10)
		err := m.Transfer(accA, accB, btc, money.FromRaw(1))
		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("want ErrAccountNotFound, got %v", err)
		}
	})

	t.Run("rejects_unknown_source_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, brl, 10)
		err := m.Transfer(accA, accB, btc, money.FromRaw(1))
		if !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("want ErrAssetNotFound, got %v", err)
		}
	})

	t.Run("rejects_insufficient_reserved", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 10)
		err := m.Transfer(accA, accB, btc, money.FromRaw(11))
		if !errors.Is(err, ErrInsufficientReserved) {
			t.Fatalf("want ErrInsufficientReserved, got %v", err)
		}
		// Nothing partially moved.
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 90 || b.Reserved.Raw() != 10 {
			t.Fatalf("source mutated on failed transfer: %+v", b)
		}
		if got := m.GetAllBalances(accB); len(got) != 0 {
			t.Fatalf("destination row created on failed transfer: %+v", got)
		}
		assertInvariants(t, m)
	})

	t.Run("rejects_self_transfer", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		mustReserve(t, m, accA, btc, 50)
		err := m.Transfer(accA, accA, btc, money.FromRaw(10))
		if !errors.Is(err, ErrSelfTransfer) {
			t.Fatalf("want ErrSelfTransfer, got %v", err)
		}
		if b := getBal(t, m, accA, btc); b.Available.Raw() != 50 || b.Reserved.Raw() != 50 {
			t.Fatalf("self-transfer mutated state: %+v", b)
		}
	})

	t.Run("rejects_zero_and_negative", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		mustReserve(t, m, accA, btc, 5)
		for _, raw := range []int64{0, -1} {
			err := m.Transfer(accA, accB, btc, money.FromRaw(raw))
			if !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("Transfer(%d) want ErrInvalidAmount, got %v", raw, err)
			}
		}
	})
}

// TestTransferConservation: sum(Total) across the two participants is
// invariant under any Transfer sequence. This is the invariant the
// matcher relies on to claim "no money is minted or burned on a fill".
func TestTransferConservation(t *testing.T) {
	t.Parallel()
	m := NewManager()
	mustCredit(t, m, accA, btc, 1_000)
	mustCredit(t, m, accB, btc, 250)
	mustReserve(t, m, accA, btc, 600)
	mustReserve(t, m, accB, btc, 100)

	sumBefore := getBal(t, m, accA, btc).Total.Raw() + getBal(t, m, accB, btc).Total.Raw()

	steps := []int64{10, 25, 100, 50, 5, 1, 200}
	for _, s := range steps {
		if err := m.Transfer(accA, accB, btc, money.FromRaw(s)); err != nil {
			t.Fatalf("Transfer(%d) err: %v", s, err)
		}
		assertInvariants(t, m)
	}

	sumAfter := getBal(t, m, accA, btc).Total.Raw() + getBal(t, m, accB, btc).Total.Raw()
	if sumBefore != sumAfter {
		t.Fatalf("sum Total not conserved: before=%d after=%d", sumBefore, sumAfter)
	}
}

// --- GetBalance / GetAllBalances ------------------------------------------

func TestManager_GetBalance(t *testing.T) {
	t.Parallel()

	t.Run("happy", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		b, err := m.GetBalance(accA, btc)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if b.Total.Raw() != 10 {
			t.Fatalf("Total = %d", b.Total.Raw())
		}
	})

	t.Run("unknown_account", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		_, err := m.GetBalance(accA, btc)
		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("want ErrAccountNotFound, got %v", err)
		}
	})

	t.Run("unknown_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		_, err := m.GetBalance(accA, brl)
		if !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("want ErrAssetNotFound, got %v", err)
		}
	})

	t.Run("returns_copy_not_alias", func(t *testing.T) {
		t.Parallel()
		// Amount is a value type, so "mutation via snapshot" isn't
		// reachable anyway; this test documents the contract and
		// guards against regressions if Balance grows a pointer field.
		m := NewManager()
		mustCredit(t, m, accA, btc, 100)
		b1, _ := m.GetBalance(accA, btc)
		mustCredit(t, m, accA, btc, 50)
		b2, _ := m.GetBalance(accA, btc)
		if b1.Total.Raw() == b2.Total.Raw() {
			t.Fatalf("snapshot not independent: b1=%+v b2=%+v", b1, b2)
		}
	})
}

func TestManager_GetAllBalances(t *testing.T) {
	t.Parallel()

	t.Run("happy_multi_asset", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		mustCredit(t, m, accA, brl, 500)
		mustCredit(t, m, accA, usd, 25)

		got := m.GetAllBalances(accA)
		if len(got) != 3 {
			t.Fatalf("want 3 assets, got %d", len(got))
		}
		if got[btc].Total.Raw() != 10 || got[brl].Total.Raw() != 500 || got[usd].Total.Raw() != 25 {
			t.Fatalf("unexpected: %+v", got)
		}
	})

	t.Run("unknown_account_returns_empty_map_no_error", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		got := m.GetAllBalances(accA)
		if got == nil {
			t.Fatalf("want non-nil empty map, got nil")
		}
		if len(got) != 0 {
			t.Fatalf("want empty map, got %+v", got)
		}
	})

	t.Run("snapshot_independent_of_manager", func(t *testing.T) {
		t.Parallel()
		m := NewManager()
		mustCredit(t, m, accA, btc, 10)
		snap := m.GetAllBalances(accA)
		// Mutating the returned map must not affect the Manager.
		delete(snap, btc)
		snap[brl] = Balance{}
		// Fresh read must still show BTC and nothing else.
		fresh := m.GetAllBalances(accA)
		if len(fresh) != 1 || fresh[btc].Total.Raw() != 10 {
			t.Fatalf("manager map aliased to caller: fresh=%+v", fresh)
		}
	})
}

// --- Concurrency ----------------------------------------------------------

// TestConcurrent_Race fires a mixed workload from many goroutines against
// a single Manager, with a sync.WaitGroup barrier so every goroutine hits
// the lock around the same time. We are not testing deterministic end
// values — we are testing that (a) the race detector stays quiet, (b)
// the class invariant holds at the end, and (c) summed Total across the
// participant accounts equals the pre-computed analytical value (no
// minting, no burning).
//
// Workload per goroutine:
//   - Credit  +2 units of BTC to accA
//   - Credit  +1 unit  of BTC to accB
//   - Reserve  1 unit  of BTC on accA (if available)
//   - Release  1 unit  of BTC on accA (if reserved)
//   - Debit    1 unit  of BTC on accB (if available)
//
// The calls that may race on preconditions (Reserve/Release/Debit) wrap
// their error as informational: Manager rejects them cleanly under
// pressure, the test just has to make sure errors are benign sentinels.
func TestConcurrent_Race(t *testing.T) {
	t.Parallel()

	m := NewManager()
	// Seed so the first Reserve/Debit have something to bite.
	mustCredit(t, m, accA, btc, 1_000_000)
	mustCredit(t, m, accB, btc, 1_000_000)

	const goroutines = 100
	var start sync.WaitGroup
	var done sync.WaitGroup
	start.Add(1)
	done.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		seed := int64(i)
		go func() {
			defer done.Done()
			r := rand.New(rand.NewSource(seed))
			start.Wait()
			for j := 0; j < 50; j++ {
				// Credit (always succeeds on a valid row).
				if err := m.Credit(accA, btc, money.FromRaw(2)); err != nil {
					t.Errorf("Credit A err: %v", err)
					return
				}
				if err := m.Credit(accB, btc, money.FromRaw(1)); err != nil {
					t.Errorf("Credit B err: %v", err)
					return
				}
				// Reserve: may race out due to Available shrinking,
				// but the only valid errors are the "insufficient" sentinels.
				if err := m.Reserve(accA, btc, money.FromRaw(1)); err != nil &&
					!errors.Is(err, ErrInsufficientAvailable) {
					t.Errorf("unexpected Reserve err: %v", err)
					return
				}
				// Release: valid iff reserved>=1 at the moment. Accept
				// the insufficient-reserved sentinel as benign.
				if err := m.Release(accA, btc, money.FromRaw(1)); err != nil &&
					!errors.Is(err, ErrInsufficientReserved) {
					t.Errorf("unexpected Release err: %v", err)
					return
				}
				// Debit: always succeeds under the seeded balance.
				if err := m.Debit(accB, btc, money.FromRaw(1)); err != nil {
					t.Errorf("Debit B err: %v", err)
					return
				}
				// Give the scheduler a nudge so interleavings are varied.
				if r.Intn(4) == 0 {
					// no-op read to force an RLock path inside the critical section ordering.
					_ = m.GetAllBalances(accA)
				}
			}
		}()
	}

	start.Done()
	done.Wait()

	assertInvariants(t, m)

	// Analytical check: Credits and Debits balance out to a deterministic sum
	// regardless of Reserve/Release interleavings (they do not touch Total).
	//   accA: Total = 1_000_000 + 2 * 50 * goroutines
	//   accB: Total = 1_000_000 + (1-1) * 50 * goroutines = 1_000_000
	wantTotalA := int64(1_000_000) + 2*50*int64(goroutines)
	wantTotalB := int64(1_000_000)

	if a := getBal(t, m, accA, btc); a.Total.Raw() != wantTotalA {
		t.Fatalf("A total = %d, want %d", a.Total.Raw(), wantTotalA)
	}
	if b := getBal(t, m, accB, btc); b.Total.Raw() != wantTotalB {
		t.Fatalf("B total = %d, want %d", b.Total.Raw(), wantTotalB)
	}
}

// Sanity-print helper referenced in test failures; exported-shape preserved
// to keep the race test's Errorf messages useful.
var _ = fmt.Sprintf

// --- Overflow branches ----------------------------------------------------

// Credit must surface overflow instead of silently wrapping int64. We
// seed the account at MaxInt64 and try to credit one more unit.
func TestManager_Credit_Overflow(t *testing.T) {
	t.Parallel()
	m := NewManager()
	mustCredit(t, m, accA, btc, math.MaxInt64)
	err := m.Credit(accA, btc, money.FromRaw(1))
	if err == nil {
		t.Fatalf("want overflow error, got nil")
	}
	if errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("overflow must not be classified as ErrInvalidAmount: %v", err)
	}
	// The original balance is unchanged.
	if b := getBal(t, m, accA, btc); b.Total.Raw() != math.MaxInt64 {
		t.Fatalf("credit partially applied: %+v", b)
	}
}

// Transfer must surface overflow on the destination's Available side
// without touching the source. We seed `to` at MaxInt64 and try to
// transfer 1 unit in.
func TestManager_Transfer_DestinationOverflow(t *testing.T) {
	t.Parallel()
	m := NewManager()
	// Source has 1 reserved unit of BTC.
	mustCredit(t, m, accA, btc, 2)
	mustReserve(t, m, accA, btc, 1)
	// Destination already holds MaxInt64 available BTC.
	mustCredit(t, m, accB, btc, math.MaxInt64)

	err := m.Transfer(accA, accB, btc, money.FromRaw(1))
	if err == nil {
		t.Fatalf("want overflow error, got nil")
	}
	// Neither side was mutated.
	if a := getBal(t, m, accA, btc); a.Reserved.Raw() != 1 || a.Available.Raw() != 1 {
		t.Fatalf("source mutated on overflow: %+v", a)
	}
	if b := getBal(t, m, accB, btc); b.Total.Raw() != math.MaxInt64 {
		t.Fatalf("destination mutated on overflow: %+v", b)
	}
}
