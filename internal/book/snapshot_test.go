package book

import (
	"fmt"
	"testing"

	"github.com/cMarianno/clob/internal/domain"
)

// TestSnapshot_EmptyBook returns empty slices, not nil, and preserves
// the symbol.
func TestSnapshot_EmptyBook(t *testing.T) {
	b := NewBook(testSymbol)
	s := b.Snapshot(10)
	if s.Symbol != testSymbol {
		t.Fatalf("Symbol: want %s got %s", testSymbol, s.Symbol)
	}
	if s.Bids == nil || s.Asks == nil {
		t.Fatalf("Snapshot of empty book must return non-nil slices")
	}
	if len(s.Bids) != 0 || len(s.Asks) != 0 {
		t.Fatalf("empty snapshot: want len 0, got bids=%d asks=%d", len(s.Bids), len(s.Asks))
	}
}

// TestSnapshot_OrderingAndAggregation builds a non-trivial book and
// checks (a) bids descending, (b) asks ascending, (c) aggQty equals the
// sum of Remaining per level, (d) OrderCnt matches.
func TestSnapshot_OrderingAndAggregation(t *testing.T) {
	b := NewBook(testSymbol)
	// Bids: three orders at 100, one at 101, two at 99.
	bids := []struct {
		id, price, qty string
	}{
		{"b1", "100", "1"},
		{"b2", "100", "2"},
		{"b3", "100", "3"},
		{"b4", "101", "1"},
		{"b5", "99", "4"},
		{"b6", "99", "1"},
	}
	for _, o := range bids {
		if err := b.Add(newOrder(t, o.id, "A", testSymbol, domain.SideBuy, o.price, o.qty)); err != nil {
			t.Fatal(err)
		}
	}

	// Asks: one at 110, two at 111.
	asks := []struct {
		id, price, qty string
	}{
		{"a1", "111", "2"},
		{"a2", "110", "5"},
		{"a3", "111", "3"},
	}
	for _, o := range asks {
		if err := b.Add(newOrder(t, o.id, "B", testSymbol, domain.SideSell, o.price, o.qty)); err != nil {
			t.Fatal(err)
		}
	}

	s := b.Snapshot(0) // 0 means unbounded
	if len(s.Bids) != 3 {
		t.Fatalf("bid levels: want 3 got %d", len(s.Bids))
	}
	if len(s.Asks) != 2 {
		t.Fatalf("ask levels: want 2 got %d", len(s.Asks))
	}

	// Descending bids: 101, 100, 99.
	wantBidPrices := []string{"101", "100", "99"}
	wantBidAgg := []string{"1", "6", "5"}
	wantBidCnt := []int{1, 3, 2}
	for i := range s.Bids {
		if !s.Bids[i].Price.Equal(mustAmount(t, wantBidPrices[i])) {
			t.Fatalf("bid[%d] price: want %s got %s", i, wantBidPrices[i], s.Bids[i].Price)
		}
		if !s.Bids[i].AggQty.Equal(mustAmount(t, wantBidAgg[i])) {
			t.Fatalf("bid[%d] aggQty: want %s got %s", i, wantBidAgg[i], s.Bids[i].AggQty)
		}
		if s.Bids[i].OrderCnt != wantBidCnt[i] {
			t.Fatalf("bid[%d] cnt: want %d got %d", i, wantBidCnt[i], s.Bids[i].OrderCnt)
		}
	}

	// Ascending asks: 110, 111.
	wantAskPrices := []string{"110", "111"}
	wantAskAgg := []string{"5", "5"}
	wantAskCnt := []int{1, 2}
	for i := range s.Asks {
		if !s.Asks[i].Price.Equal(mustAmount(t, wantAskPrices[i])) {
			t.Fatalf("ask[%d] price: want %s got %s", i, wantAskPrices[i], s.Asks[i].Price)
		}
		if !s.Asks[i].AggQty.Equal(mustAmount(t, wantAskAgg[i])) {
			t.Fatalf("ask[%d] aggQty: want %s got %s", i, wantAskAgg[i], s.Asks[i].AggQty)
		}
		if s.Asks[i].OrderCnt != wantAskCnt[i] {
			t.Fatalf("ask[%d] cnt: want %d got %d", i, wantAskCnt[i], s.Asks[i].OrderCnt)
		}
	}
}

// TestSnapshot_DepthTruncation truncates to the best N levels per side.
func TestSnapshot_DepthTruncation(t *testing.T) {
	b := NewBook(testSymbol)
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("b%d", i)
		price := fmt.Sprintf("%d", 100+i)
		if err := b.Add(newOrder(t, id, "A", testSymbol, domain.SideBuy, price, "1")); err != nil {
			t.Fatal(err)
		}
	}
	s := b.Snapshot(2)
	if len(s.Bids) != 2 {
		t.Fatalf("bids len: want 2 got %d", len(s.Bids))
	}
	// Best two bids from {100..104} descending are 104, 103.
	if !s.Bids[0].Price.Equal(mustAmount(t, "104")) {
		t.Fatalf("top bid: want 104 got %s", s.Bids[0].Price)
	}
	if !s.Bids[1].Price.Equal(mustAmount(t, "103")) {
		t.Fatalf("second bid: want 103 got %s", s.Bids[1].Price)
	}
}

// TestSnapshot_NegativeDepthClamped ensures a negative depth does not
// panic and is treated as 0 (empty).
func TestSnapshot_NegativeDepthClamped(t *testing.T) {
	b := NewBook(testSymbol)
	if err := b.Add(newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "1")); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot(-1)
	// Negative clamped to 0 → unbounded is depth > 0 per Snapshot's
	// contract, so 0/negative means "unbounded". Verify unbounded:
	// all live levels present.
	if len(s.Bids) != 1 {
		t.Fatalf("depth=-1 should be treated as unbounded; got %d bids", len(s.Bids))
	}
}

// TestSnapshot_ExcludesDeadLevels ensures a level that went empty is
// not reported even though its price may still sit in the heap until
// the next purge.
func TestSnapshot_ExcludesDeadLevels(t *testing.T) {
	b := NewBook(testSymbol)
	if err := b.Add(newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "1")); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(newOrder(t, "o2", "A", testSymbol, domain.SideBuy, "99", "1")); err != nil {
		t.Fatal(err)
	}
	// Drain the 100 level — it becomes dead until purge.
	if _, err := b.Cancel("o1"); err != nil {
		t.Fatal(err)
	}

	s := b.Snapshot(0)
	if len(s.Bids) != 1 {
		t.Fatalf("bids: want 1 live level got %d", len(s.Bids))
	}
	if !s.Bids[0].Price.Equal(mustAmount(t, "99")) {
		t.Fatalf("bid price: want 99 got %s", s.Bids[0].Price)
	}
}
