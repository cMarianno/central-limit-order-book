package account

import (
	"fmt"

	"github.com/cMarianno/clob/internal/money"
)

// Balance is an immutable snapshot: Total == Available + Reserved, all non-negative.
type Balance struct {
	Total     money.Amount
	Available money.Amount
	Reserved  money.Amount
}

func (b Balance) Validate() error {
	if b.Total.IsNegative() || b.Available.IsNegative() || b.Reserved.IsNegative() {
		return fmt.Errorf("invalid balance: negative component total=%s available=%s reserved=%s",
			b.Total, b.Available, b.Reserved)
	}
	sum, err := b.Available.Add(b.Reserved)
	if err != nil {
		return fmt.Errorf("invalid balance: available+reserved overflow: %w", err)
	}
	if !sum.Equal(b.Total) {
		return fmt.Errorf("invalid balance: total=%s != available+reserved=%s",
			b.Total, sum)
	}
	return nil
}

type balanceEntry struct {
	available money.Amount
	reserved  money.Amount
}

func (e *balanceEntry) snapshot() Balance {
	// Safe: Manager rejects writes that would push available+reserved past int64.
	total, _ := e.available.Add(e.reserved)
	return Balance{
		Total:     total,
		Available: e.available,
		Reserved:  e.reserved,
	}
}
