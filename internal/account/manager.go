package account

import (
	"fmt"
	"sync"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

type Manager struct {
	mu       sync.RWMutex
	balances map[domain.AccountID]map[domain.Asset]*balanceEntry
}

func NewManager() *Manager {
	return &Manager{
		balances: make(map[domain.AccountID]map[domain.Asset]*balanceEntry),
	}
}

func (m *Manager) Credit(acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: amount=%s", ErrInvalidAmount, amount)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry := m.getOrCreateLocked(acc, asset)
	newAvail, err := entry.available.Add(amount)
	if err != nil {
		return fmt.Errorf("credit overflow: %w", err)
	}
	entry.available = newAvail
	return nil
}

func (m *Manager) Debit(acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: amount=%s", ErrInvalidAmount, amount)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, err := m.getLocked(acc, asset)
	if err != nil {
		return err
	}
	if entry.available.Cmp(amount) < 0 {
		return fmt.Errorf("%w: have=%s want=%s", ErrInsufficientAvailable, entry.available, amount)
	}
	newAvail, err := entry.available.Sub(amount)
	if err != nil {
		return fmt.Errorf("debit: %w", err)
	}
	entry.available = newAvail
	return nil
}

func (m *Manager) Reserve(acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: amount=%s", ErrInvalidAmount, amount)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, err := m.getLocked(acc, asset)
	if err != nil {
		return err
	}
	if entry.available.Cmp(amount) < 0 {
		return fmt.Errorf("%w: have=%s want=%s", ErrInsufficientAvailable, entry.available, amount)
	}
	newAvail, err := entry.available.Sub(amount)
	if err != nil {
		return fmt.Errorf("reserve: %w", err)
	}
	newReserved, err := entry.reserved.Add(amount)
	if err != nil {
		return fmt.Errorf("reserve overflow: %w", err)
	}
	entry.available = newAvail
	entry.reserved = newReserved
	return nil
}

func (m *Manager) Release(acc domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: amount=%s", ErrInvalidAmount, amount)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, err := m.getLocked(acc, asset)
	if err != nil {
		return err
	}
	if entry.reserved.Cmp(amount) < 0 {
		return fmt.Errorf("%w: have=%s want=%s", ErrInsufficientReserved, entry.reserved, amount)
	}
	newReserved, err := entry.reserved.Sub(amount)
	if err != nil {
		return fmt.Errorf("release: %w", err)
	}
	newAvail, err := entry.available.Add(amount)
	if err != nil {
		return fmt.Errorf("release overflow: %w", err)
	}
	entry.reserved = newReserved
	entry.available = newAvail
	return nil
}

// Transfer atomically moves Reserved from one account to Available on another.
func (m *Manager) Transfer(from, to domain.AccountID, asset domain.Asset, amount money.Amount) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: amount=%s", ErrInvalidAmount, amount)
	}
	if from == to {
		return fmt.Errorf("%w: account=%s", ErrSelfTransfer, from)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	src, err := m.getLocked(from, asset)
	if err != nil {
		return err
	}
	if src.reserved.Cmp(amount) < 0 {
		return fmt.Errorf("%w: have=%s want=%s", ErrInsufficientReserved, src.reserved, amount)
	}

	dst := m.getOrCreateLocked(to, asset)

	newSrcReserved, err := src.reserved.Sub(amount)
	if err != nil {
		return fmt.Errorf("transfer src: %w", err)
	}
	newDstAvail, err := dst.available.Add(amount)
	if err != nil {
		return fmt.Errorf("transfer dst: %w", err)
	}
	src.reserved = newSrcReserved
	dst.available = newDstAvail
	return nil
}

func (m *Manager) GetBalance(acc domain.AccountID, asset domain.Asset) (Balance, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entry, err := m.getLocked(acc, asset)
	if err != nil {
		return Balance{}, err
	}
	return entry.snapshot(), nil
}

func (m *Manager) GetAllBalances(acc domain.AccountID) map[domain.Asset]Balance {
	m.mu.RLock()
	defer m.mu.RUnlock()

	assets, ok := m.balances[acc]
	if !ok {
		return map[domain.Asset]Balance{}
	}
	out := make(map[domain.Asset]Balance, len(assets))
	for asset, entry := range assets {
		out[asset] = entry.snapshot()
	}
	return out
}

func (m *Manager) getLocked(acc domain.AccountID, asset domain.Asset) (*balanceEntry, error) {
	assets, ok := m.balances[acc]
	if !ok {
		return nil, fmt.Errorf("%w: account=%s", ErrAccountNotFound, acc)
	}
	entry, ok := assets[asset]
	if !ok {
		return nil, fmt.Errorf("%w: account=%s asset=%s", ErrAssetNotFound, acc, asset)
	}
	return entry, nil
}

func (m *Manager) getOrCreateLocked(acc domain.AccountID, asset domain.Asset) *balanceEntry {
	assets, ok := m.balances[acc]
	if !ok {
		assets = make(map[domain.Asset]*balanceEntry)
		m.balances[acc] = assets
	}
	entry, ok := assets[asset]
	if !ok {
		entry = &balanceEntry{}
		assets[asset] = entry
	}
	return entry
}
