package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/book"
	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/engine"
)

// Line-oriented output for clean diffs in acceptance tests; no trailing newline.

func formatPlaceResult(res engine.PlaceResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "OK order=%s status=%s remaining=%s",
		res.OrderID, res.Status, res.Remaining)
	for _, t := range res.Trades {
		fmt.Fprintf(&b, "\n  trade=%s price=%s qty=%s maker=%s taker=%s",
			t.ID, t.Price, t.Quantity, t.MakerOrder, t.TakerOrder)
	}
	return b.String()
}

func formatCancelResult(res engine.CancelResult) string {
	// released=0 is intentional: signals the order had already fully filled
	return fmt.Sprintf("OK order=%s status=%s released=%s %s",
		res.Order.ID, res.Order.Status, res.Released, res.Asset)
}

func formatBook(snap book.Snapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n  BIDS:", snap.Symbol)
	if len(snap.Bids) == 0 {
		b.WriteString("\n    <empty>")
	} else {
		for _, lvl := range snap.Bids {
			fmt.Fprintf(&b, "\n    %s  %s  (%d order%s)",
				lvl.Price, lvl.AggQty, lvl.OrderCnt, plural(lvl.OrderCnt))
		}
	}
	b.WriteString("\n  ASKS:")
	if len(snap.Asks) == 0 {
		b.WriteString("\n    <empty>")
	} else {
		for _, lvl := range snap.Asks {
			fmt.Fprintf(&b, "\n    %s  %s  (%d order%s)",
				lvl.Price, lvl.AggQty, lvl.OrderCnt, plural(lvl.OrderCnt))
		}
	}
	return b.String()
}

// formatBalances sorts by asset for stable output across map iterations.
func formatBalances(acc domain.AccountID, bals map[domain.Asset]account.Balance) string {
	var b strings.Builder
	fmt.Fprintf(&b, "account=%s", acc)
	if len(bals) == 0 {
		b.WriteString("\n  <no balances>")
		return b.String()
	}
	assets := make([]string, 0, len(bals))
	for a := range bals {
		assets = append(assets, string(a))
	}
	sort.Strings(assets)
	for _, a := range assets {
		bal := bals[domain.Asset(a)]
		fmt.Fprintf(&b, "\n  %s  total=%s available=%s reserved=%s",
			a, bal.Total, bal.Available, bal.Reserved)
	}
	return b.String()
}

// formatOrders sorts by (symbol, side, price, id) for deterministic output.
func formatOrders(acc domain.AccountID, orders []domain.Order) string {
	var b strings.Builder
	fmt.Fprintf(&b, "account=%s orders=%d", acc, len(orders))
	if len(orders) == 0 {
		return b.String()
	}
	sorted := make([]domain.Order, len(orders))
	copy(sorted, orders)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Symbol != b.Symbol {
			return a.Symbol < b.Symbol
		}
		if a.Side != b.Side {
			return a.Side < b.Side
		}
		if c := a.Price.Cmp(b.Price); c != 0 {
			return c < 0
		}
		return a.ID < b.ID
	})
	for _, o := range sorted {
		fmt.Fprintf(&b, "\n  %s  %s  %s  price=%s  remaining=%s  status=%s",
			o.ID, o.Symbol, o.Side, o.Price, o.Remaining, o.Status)
	}
	return b.String()
}

func formatTrades(sym domain.Symbol, trades []domain.Trade) string {
	var b strings.Builder
	fmt.Fprintf(&b, "symbol=%s trades=%d", sym, len(trades))
	for _, t := range trades {
		fmt.Fprintf(&b, "\n  %s  price=%s  qty=%s  maker=%s  taker=%s  taker_side=%s",
			t.ID, t.Price, t.Quantity, t.MakerOrder, t.TakerOrder, t.TakerSide)
	}
	return b.String()
}

// formatHistory renders trades where acc was maker or taker, across instruments.
func formatHistory(acc domain.AccountID, trades []domain.Trade) string {
	var b strings.Builder
	fmt.Fprintf(&b, "account=%s trades=%d", acc, len(trades))
	for _, t := range trades {
		role := "maker"
		if t.TakerAcct == acc {
			role = "taker"
		}
		fmt.Fprintf(&b, "\n  %s  %s  %s  price=%s  qty=%s  role=%s",
			t.ID, t.Symbol, t.TakerSide, t.Price, t.Quantity, role)
	}
	return b.String()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
