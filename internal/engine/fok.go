package engine

import (
	"github.com/cMarianno/clob/internal/book"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// hasFullLiquidity checks the opposite side (minus the taker's own resting orders) covers `need`.
func hasFullLiquidity(
	bk *book.Book,
	takerSide domain.Side,
	takerLimit money.Amount,
	need money.Amount,
	takerAccount domain.AccountID,
) bool {
	opposite := takerSide.Opposite()
	snap := bk.Snapshot(1 << 30)
	var levels []book.Level
	if opposite == domain.SideBuy {
		levels = snap.Bids
	} else {
		levels = snap.Asks
	}

	// own qty per price on the opposite side — will be skipped by STP
	deduct := make(map[money.Amount]money.Amount)
	if takerAccount != "" {
		own := bk.OrdersByAccount(takerAccount)
		for _, o := range own {
			if o.Side != opposite {
				continue
			}
			existing := deduct[o.Price]
			sum, err := existing.Add(o.Remaining)
			if err != nil {
				// on overflow keep existing rather than over-counting
				sum = existing
			}
			deduct[o.Price] = sum
		}
	}

	var accumulated money.Amount
	for _, lvl := range levels {
		if !crosses(takerSide, takerLimit, lvl.Price) {
			break
		}
		available := lvl.AggQty
		if d, ok := deduct[lvl.Price]; ok {
			adjusted, err := available.Sub(d)
			if err != nil || adjusted.IsNegative() {
				continue
			}
			available = adjusted
		}
		if !available.IsPositive() {
			continue
		}
		sum, err := accumulated.Add(available)
		if err != nil {
			// overflow means the book already exceeds `need`
			return true
		}
		accumulated = sum
		if accumulated.Cmp(need) >= 0 {
			return true
		}
	}
	return accumulated.Cmp(need) >= 0
}
