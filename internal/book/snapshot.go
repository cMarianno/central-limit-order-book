package book

import (
	"sort"

	"github.com/cMarianno/clob/internal/money"
)

type Level struct {
	Price    money.Amount
	AggQty   money.Amount
	OrderCnt int
}

// Snapshot: bids desc, asks asc (best first), both slices freshly owned.
type Snapshot struct {
	Symbol string
	Bids   []Level
	Asks   []Level
}

// Snapshot returns the top `depth` levels per side (0 or negative = all).
func (b *Book) Snapshot(depth int) Snapshot {
	if depth < 0 {
		depth = 0
	}
	return Snapshot{
		Symbol: string(b.symbol),
		Bids:   snapshotSide(b.bids, depth, true),
		Asks:   snapshotSide(b.asks, depth, false),
	}
}

func snapshotSide(s *side, depth int, descending bool) []Level {
	levels := make([]Level, 0, len(s.levels))
	for _, lvl := range s.levels {
		if lvl.dead || lvl.isEmpty() {
			continue
		}
		levels = append(levels, Level{
			Price:    lvl.price,
			AggQty:   lvl.aggQty,
			OrderCnt: lvl.orders.Len(),
		})
	}
	sort.Slice(levels, func(i, j int) bool {
		c := levels[i].Price.Cmp(levels[j].Price)
		if descending {
			return c > 0
		}
		return c < 0
	})
	if depth > 0 && len(levels) > depth {
		levels = levels[:depth]
	}
	return levels
}
