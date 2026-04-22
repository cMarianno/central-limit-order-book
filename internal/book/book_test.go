package book

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

func mustAmount(t *testing.T, s string) money.Amount {
	t.Helper()
	a, err := money.Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return a
}

func newOrder(t *testing.T, id, account, symbol string, side domain.Side, price, qty string) *domain.Order {
	t.Helper()
	ord, err := domain.NewOrder(
		domain.OrderID(id),
		domain.AccountID(account),
		domain.Symbol(symbol),
		side,
		mustAmount(t, price),
		mustAmount(t, qty),
		domain.TimeInForceGTC,
		time.Unix(0, 0),
	)
	if err != nil {
		t.Fatalf("new order %q: %v", id, err)
	}
	return &ord
}

const testSymbol = "BTC/BRL"

func TestNewBook(t *testing.T) {
	b := NewBook(testSymbol)
	if b.Symbol() != testSymbol {
		t.Fatalf("Symbol: want %s got %s", testSymbol, b.Symbol())
	}
	if b.Len() != 0 {
		t.Fatalf("Len: want 0 got %d", b.Len())
	}
	if _, _, ok := b.BestBid(); ok {
		t.Fatalf("BestBid: empty book should return !ok")
	}
	if _, _, ok := b.BestAsk(); ok {
		t.Fatalf("BestAsk: empty book should return !ok")
	}
	if _, ok := b.Peek(domain.SideBuy); ok {
		t.Fatalf("Peek buy: empty book should return !ok")
	}
	if _, ok := b.Peek(domain.SideSell); ok {
		t.Fatalf("Peek sell: empty book should return !ok")
	}
}

// TestAdd_Validation covers every rejection branch of Book.Add.
func TestAdd_Validation(t *testing.T) {
	b := NewBook(testSymbol)
	good := newOrder(t, "o1", "acc", testSymbol, domain.SideBuy, "100", "1")

	t.Run("nil order", func(t *testing.T) {
		if err := b.Add(nil); !errors.Is(err, ErrInvalidOrder) {
			t.Fatalf("want ErrInvalidOrder, got %v", err)
		}
	})

	t.Run("symbol mismatch", func(t *testing.T) {
		wrong := newOrder(t, "o2", "acc", "ETH/BRL", domain.SideBuy, "100", "1")
		if err := b.Add(wrong); !errors.Is(err, ErrSymbolMismatch) {
			t.Fatalf("want ErrSymbolMismatch, got %v", err)
		}
	})

	t.Run("terminal status rejected", func(t *testing.T) {
		ord := newOrder(t, "o3", "acc", testSymbol, domain.SideBuy, "100", "1")
		ord.Status = domain.OrderStatusCanceled
		if err := b.Add(ord); !errors.Is(err, ErrInvalidOrder) {
			t.Fatalf("want ErrInvalidOrder, got %v", err)
		}
	})

	t.Run("status unknown rejected", func(t *testing.T) {
		ord := newOrder(t, "o4", "acc", testSymbol, domain.SideBuy, "100", "1")
		ord.Status = domain.OrderStatusUnknown
		if err := b.Add(ord); !errors.Is(err, ErrInvalidOrder) {
			t.Fatalf("want ErrInvalidOrder, got %v", err)
		}
	})

	t.Run("remaining zero", func(t *testing.T) {
		ord := newOrder(t, "o5", "acc", testSymbol, domain.SideBuy, "100", "1")
		ord.Remaining = money.Amount{}
		if err := b.Add(ord); !errors.Is(err, ErrInvalidOrder) {
			t.Fatalf("want ErrInvalidOrder, got %v", err)
		}
	})

	t.Run("invalid side raw literal", func(t *testing.T) {
		// Build a raw literal that bypasses NewOrder's validation.
		ord := &domain.Order{
			ID:        "o6",
			Account:   "acc",
			Symbol:    testSymbol,
			Side:      domain.SideUnknown,
			Price:     mustAmount(t, "100"),
			Quantity:  mustAmount(t, "1"),
			Remaining: mustAmount(t, "1"),
			Status:    domain.OrderStatusNew,
			TIF:       domain.TimeInForceGTC,
		}
		if err := b.Add(ord); !errors.Is(err, ErrInvalidSide) {
			t.Fatalf("want ErrInvalidSide, got %v", err)
		}
	})

	t.Run("duplicate id", func(t *testing.T) {
		b2 := NewBook(testSymbol)
		if err := b2.Add(good); err != nil {
			t.Fatalf("first add: %v", err)
		}
		dup := newOrder(t, "o1", "acc", testSymbol, domain.SideBuy, "100", "2")
		if err := b2.Add(dup); !errors.Is(err, ErrDuplicateOrder) {
			t.Fatalf("want ErrDuplicateOrder, got %v", err)
		}
	})

	t.Run("non-positive price raw literal", func(t *testing.T) {
		// Only reachable by bypassing NewOrder, which already validates
		// price > 0. Raw literal simulates the defensive branch.
		ord := &domain.Order{
			ID:        "px0",
			Account:   "acc",
			Symbol:    testSymbol,
			Side:      domain.SideBuy,
			Price:     money.Amount{},
			Quantity:  mustAmount(t, "1"),
			Remaining: mustAmount(t, "1"),
			Status:    domain.OrderStatusNew,
			TIF:       domain.TimeInForceGTC,
		}
		if err := b.Add(ord); !errors.Is(err, ErrInvalidOrder) {
			t.Fatalf("want ErrInvalidOrder got %v", err)
		}
	})
}

// TestAdd_ReAddToDrainedLevel ensures that, after a price level is
// evicted by a cancel, a subsequent Add at the same price rebuilds a
// fresh level and the heap stays consistent. This exercises the
// levelAt path where the old entry is no longer in the map.
func TestAdd_ReAddToDrainedLevel(t *testing.T) {
	b := NewBook(testSymbol)
	first := newOrder(t, "first", "A", testSymbol, domain.SideBuy, "100", "1")
	if err := b.Add(first); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Cancel("first"); err != nil {
		t.Fatal(err)
	}
	// Force a purge so the dead heap entry is gone.
	_, _, ok := b.BestBid()
	if ok {
		t.Fatalf("BestBid after cancel should be empty")
	}

	second := newOrder(t, "second", "A", testSymbol, domain.SideBuy, "100", "2")
	if err := b.Add(second); err != nil {
		t.Fatal(err)
	}
	p, q, _ := b.BestBid()
	if !p.Equal(mustAmount(t, "100")) || !q.Equal(mustAmount(t, "2")) {
		t.Fatalf("BestBid after re-add: want (100,2) got (%s,%s)", p, q)
	}
}

// TestAdd_SingleOrderPerSide verifies the simplest happy path and the
// exposed state (BestBid, BestAsk, Len, Peek).
func TestAdd_SingleOrderPerSide(t *testing.T) {
	b := NewBook(testSymbol)
	bid := newOrder(t, "b1", "A", testSymbol, domain.SideBuy, "100", "2")
	ask := newOrder(t, "a1", "B", testSymbol, domain.SideSell, "110", "3")

	if err := b.Add(bid); err != nil {
		t.Fatalf("add bid: %v", err)
	}
	if err := b.Add(ask); err != nil {
		t.Fatalf("add ask: %v", err)
	}

	if b.Len() != 2 {
		t.Fatalf("Len: want 2 got %d", b.Len())
	}

	p, q, ok := b.BestBid()
	if !ok || !p.Equal(mustAmount(t, "100")) || !q.Equal(mustAmount(t, "2")) {
		t.Fatalf("BestBid: want (100, 2, true), got (%s, %s, %v)", p, q, ok)
	}
	p, q, ok = b.BestAsk()
	if !ok || !p.Equal(mustAmount(t, "110")) || !q.Equal(mustAmount(t, "3")) {
		t.Fatalf("BestAsk: want (110, 3, true), got (%s, %s, %v)", p, q, ok)
	}

	head, ok := b.Peek(domain.SideBuy)
	if !ok || head.ID != "b1" {
		t.Fatalf("Peek buy: want b1, got ok=%v id=%v", ok, head)
	}
	head, ok = b.Peek(domain.SideSell)
	if !ok || head.ID != "a1" {
		t.Fatalf("Peek sell: want a1, got ok=%v id=%v", ok, head)
	}
}

// TestAdd_MultipleLevels_Ordering builds a realistic ladder and checks
// that best-bid/best-ask reflect the correct extremes, independent of
// insertion order.
func TestAdd_MultipleLevels_Ordering(t *testing.T) {
	b := NewBook(testSymbol)
	// Bids inserted out of order; best should be the maximum (105).
	for i, p := range []string{"100", "102", "105", "98", "101"} {
		o := newOrder(t, fmt.Sprintf("b%d", i), "A", testSymbol, domain.SideBuy, p, "1")
		if err := b.Add(o); err != nil {
			t.Fatalf("add bid %s: %v", p, err)
		}
	}
	// Asks inserted out of order; best should be the minimum (109).
	for i, p := range []string{"115", "112", "109", "120", "111"} {
		o := newOrder(t, fmt.Sprintf("a%d", i), "B", testSymbol, domain.SideSell, p, "1")
		if err := b.Add(o); err != nil {
			t.Fatalf("add ask %s: %v", p, err)
		}
	}

	p, _, _ := b.BestBid()
	if !p.Equal(mustAmount(t, "105")) {
		t.Fatalf("BestBid price: want 105 got %s", p)
	}
	p, _, _ = b.BestAsk()
	if !p.Equal(mustAmount(t, "109")) {
		t.Fatalf("BestAsk price: want 109 got %s", p)
	}
}

// TestAdd_SamePriceFIFO checks price-time priority within a level: the
// earliest insertion must be returned by Peek and be the first order
// removed by RemoveTop.
func TestAdd_SamePriceFIFO(t *testing.T) {
	b := NewBook(testSymbol)
	for i, id := range []string{"first", "second", "third", "fourth"} {
		o := newOrder(t, id, "A", testSymbol, domain.SideBuy, "100", fmt.Sprintf("%d", i+1))
		if err := b.Add(o); err != nil {
			t.Fatalf("add %s: %v", id, err)
		}
	}

	expected := []string{"first", "second", "third", "fourth"}
	for _, want := range expected {
		head, ok := b.Peek(domain.SideBuy)
		if !ok || string(head.ID) != want {
			t.Fatalf("Peek: want %s got %v", want, head)
		}
		removed, err := b.RemoveTop(domain.SideBuy)
		if err != nil {
			t.Fatalf("RemoveTop: %v", err)
		}
		if string(removed.ID) != want {
			t.Fatalf("RemoveTop: want %s got %s", want, removed.ID)
		}
	}

	if b.Len() != 0 {
		t.Fatalf("Len after drain: want 0 got %d", b.Len())
	}
}

// TestCancel_Found removes each order in reverse insertion order and
// asserts that the remaining orders stay consistent.
func TestCancel_Found(t *testing.T) {
	b := NewBook(testSymbol)
	ids := []string{"o1", "o2", "o3"}
	for i, id := range ids {
		o := newOrder(t, id, "A", testSymbol, domain.SideBuy, fmt.Sprintf("%d", 100+i), "1")
		if err := b.Add(o); err != nil {
			t.Fatalf("add %s: %v", id, err)
		}
	}

	// Cancel the middle order first — it is not at the top, so the
	// heap is untouched. Book.Len drops by 1.
	if _, err := b.Cancel("o2"); err != nil {
		t.Fatalf("cancel middle: %v", err)
	}
	if b.Len() != 2 {
		t.Fatalf("Len: want 2 got %d", b.Len())
	}

	// BestBid should still be 102 (o3).
	p, _, _ := b.BestBid()
	if !p.Equal(mustAmount(t, "102")) {
		t.Fatalf("BestBid: want 102 got %s", p)
	}

	// Cancel the top — lazy deletion should kick in and BestBid should
	// fall back to 100 (o1).
	if _, err := b.Cancel("o3"); err != nil {
		t.Fatalf("cancel top: %v", err)
	}
	p, _, _ = b.BestBid()
	if !p.Equal(mustAmount(t, "100")) {
		t.Fatalf("BestBid after top cancel: want 100 got %s", p)
	}

	// Cancel the last remaining — side should be empty.
	if _, err := b.Cancel("o1"); err != nil {
		t.Fatalf("cancel last: %v", err)
	}
	if !b.bids.isEmpty() {
		t.Fatalf("bids should be empty")
	}
	if b.Len() != 0 {
		t.Fatalf("Len: want 0 got %d", b.Len())
	}
}

// TestCancel_NotFound covers the missing-id branch.
func TestCancel_NotFound(t *testing.T) {
	b := NewBook(testSymbol)
	if _, err := b.Cancel("missing"); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("want ErrOrderNotFound got %v", err)
	}

	// After adding and cancelling, a second cancel must also fail.
	o := newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "1")
	if err := b.Add(o); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := b.Cancel("o1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := b.Cancel("o1"); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("double-cancel: want ErrOrderNotFound got %v", err)
	}
}

// TestCancel_LastOrderDrainsLevel verifies that cancelling the only
// order at a price level evicts that level from the map and that the
// next BestBid reflects the next-best price.
func TestCancel_LastOrderDrainsLevel(t *testing.T) {
	b := NewBook(testSymbol)
	top := newOrder(t, "top", "A", testSymbol, domain.SideBuy, "105", "1")
	below := newOrder(t, "below", "A", testSymbol, domain.SideBuy, "100", "1")
	if err := b.Add(top); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(below); err != nil {
		t.Fatal(err)
	}

	if _, err := b.Cancel("top"); err != nil {
		t.Fatalf("cancel top: %v", err)
	}

	// The level at 105 is now dead. BestBid should be 100.
	p, _, ok := b.BestBid()
	if !ok || !p.Equal(mustAmount(t, "100")) {
		t.Fatalf("BestBid after drain: want (100, true) got (%s, %v)", p, ok)
	}
	// And the level map should no longer carry 105.
	if _, exists := b.bids.levels[mustAmount(t, "105")]; exists {
		t.Fatalf("level 105 should have been evicted from map")
	}
}

// TestReduceTop_Partial applies a fractional reduction and checks that
// the order stays at the top with the expected Remaining and status.
func TestReduceTop_Partial(t *testing.T) {
	b := NewBook(testSymbol)
	o := newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "10")
	if err := b.Add(o); err != nil {
		t.Fatal(err)
	}

	if err := b.ReduceTop(domain.SideBuy, mustAmount(t, "3")); err != nil {
		t.Fatalf("ReduceTop: %v", err)
	}

	head, ok := b.Peek(domain.SideBuy)
	if !ok {
		t.Fatalf("Peek: expected head after partial fill")
	}
	if !head.Remaining.Equal(mustAmount(t, "7")) {
		t.Fatalf("Remaining: want 7 got %s", head.Remaining)
	}
	if head.Status != domain.OrderStatusPartiallyFilled {
		t.Fatalf("Status: want PartiallyFilled got %s", head.Status)
	}
	// Level aggQty tracks Remaining.
	_, agg, _ := b.BestBid()
	if !agg.Equal(mustAmount(t, "7")) {
		t.Fatalf("aggQty: want 7 got %s", agg)
	}
}

// TestReduceTop_FullEvictsOrder verifies that zeroing Remaining via
// ReduceTop unlinks the order and exposes the next one.
func TestReduceTop_FullEvictsOrder(t *testing.T) {
	b := NewBook(testSymbol)
	first := newOrder(t, "first", "A", testSymbol, domain.SideBuy, "100", "5")
	second := newOrder(t, "second", "B", testSymbol, domain.SideBuy, "100", "2")
	if err := b.Add(first); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(second); err != nil {
		t.Fatal(err)
	}

	if err := b.ReduceTop(domain.SideBuy, mustAmount(t, "5")); err != nil {
		t.Fatalf("ReduceTop: %v", err)
	}
	if first.Status != domain.OrderStatusFilled {
		t.Fatalf("first Status: want Filled got %s", first.Status)
	}

	head, ok := b.Peek(domain.SideBuy)
	if !ok || head.ID != "second" {
		t.Fatalf("Peek: want second got %v", head)
	}
	if b.Len() != 1 {
		t.Fatalf("Len: want 1 got %d", b.Len())
	}
}

// TestReduceTop_LastEmptiesLevel verifies that when the last order at a
// level is fully consumed, the level is dropped and the next price
// becomes the new top.
func TestReduceTop_LastEmptiesLevel(t *testing.T) {
	b := NewBook(testSymbol)
	top := newOrder(t, "top", "A", testSymbol, domain.SideBuy, "105", "3")
	below := newOrder(t, "below", "A", testSymbol, domain.SideBuy, "100", "1")
	if err := b.Add(top); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(below); err != nil {
		t.Fatal(err)
	}

	if err := b.ReduceTop(domain.SideBuy, mustAmount(t, "3")); err != nil {
		t.Fatal(err)
	}

	// Level 105 drained; BestBid should now be 100.
	p, _, _ := b.BestBid()
	if !p.Equal(mustAmount(t, "100")) {
		t.Fatalf("BestBid: want 100 got %s", p)
	}
}

// TestReduceTop_EmptySide returns ErrBookEmpty.
func TestReduceTop_EmptySide(t *testing.T) {
	b := NewBook(testSymbol)
	if err := b.ReduceTop(domain.SideBuy, mustAmount(t, "1")); !errors.Is(err, ErrBookEmpty) {
		t.Fatalf("want ErrBookEmpty got %v", err)
	}
}

// TestReduceTop_OverReduction propagates domain.ErrFillExceedsRemaining.
func TestReduceTop_OverReduction(t *testing.T) {
	b := NewBook(testSymbol)
	o := newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "5")
	if err := b.Add(o); err != nil {
		t.Fatal(err)
	}
	err := b.ReduceTop(domain.SideBuy, mustAmount(t, "10"))
	if !errors.Is(err, domain.ErrFillExceedsRemaining) {
		t.Fatalf("want ErrFillExceedsRemaining got %v", err)
	}
}

// TestReduceTop_InvalidSide rejects SideUnknown.
func TestReduceTop_InvalidSide(t *testing.T) {
	b := NewBook(testSymbol)
	if err := b.ReduceTop(domain.SideUnknown, mustAmount(t, "1")); !errors.Is(err, ErrInvalidSide) {
		t.Fatalf("want ErrInvalidSide got %v", err)
	}
}

// TestRemoveTop_Basic and empty-side behaviour.
func TestRemoveTop_Basic(t *testing.T) {
	b := NewBook(testSymbol)
	o := newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "1")
	if err := b.Add(o); err != nil {
		t.Fatal(err)
	}
	removed, err := b.RemoveTop(domain.SideBuy)
	if err != nil {
		t.Fatal(err)
	}
	if removed.ID != "o1" {
		t.Fatalf("removed id: want o1 got %s", removed.ID)
	}
	if b.Len() != 0 {
		t.Fatalf("Len: want 0 got %d", b.Len())
	}
}

func TestRemoveTop_EmptySide(t *testing.T) {
	b := NewBook(testSymbol)
	if _, err := b.RemoveTop(domain.SideBuy); !errors.Is(err, ErrBookEmpty) {
		t.Fatalf("want ErrBookEmpty got %v", err)
	}
	if _, err := b.RemoveTop(domain.SideUnknown); !errors.Is(err, ErrInvalidSide) {
		t.Fatalf("want ErrInvalidSide got %v", err)
	}
}

// TestOrdersByAccount picks one account across price levels.
func TestOrdersByAccount(t *testing.T) {
	b := NewBook(testSymbol)
	orders := []*domain.Order{
		newOrder(t, "a1", "alice", testSymbol, domain.SideBuy, "100", "1"),
		newOrder(t, "a2", "alice", testSymbol, domain.SideBuy, "101", "1"),
		newOrder(t, "b1", "bob", testSymbol, domain.SideBuy, "100", "1"),
		newOrder(t, "a3", "alice", testSymbol, domain.SideSell, "110", "1"),
	}
	for _, o := range orders {
		if err := b.Add(o); err != nil {
			t.Fatal(err)
		}
	}

	got := b.OrdersByAccount("alice")
	if len(got) != 3 {
		t.Fatalf("alice: want 3 got %d", len(got))
	}
	seen := map[domain.OrderID]bool{}
	for _, o := range got {
		seen[o.ID] = true
	}
	for _, want := range []domain.OrderID{"a1", "a2", "a3"} {
		if !seen[want] {
			t.Fatalf("missing %s in alice's orders", want)
		}
	}

	// Unknown account returns empty slice (not nil) and no error.
	empty := b.OrdersByAccount("charlie")
	if empty == nil {
		t.Fatalf("OrdersByAccount(unknown) should return non-nil slice")
	}
	if len(empty) != 0 {
		t.Fatalf("OrdersByAccount(unknown): want empty got %d", len(empty))
	}
}

// TestOrdersByAccount_ReturnsValueCopy ensures mutating the returned
// slice does not corrupt the book.
func TestOrdersByAccount_ReturnsValueCopy(t *testing.T) {
	b := NewBook(testSymbol)
	o := newOrder(t, "o1", "A", testSymbol, domain.SideBuy, "100", "5")
	if err := b.Add(o); err != nil {
		t.Fatal(err)
	}
	copies := b.OrdersByAccount("A")
	copies[0].Remaining = mustAmount(t, "0")

	head, _ := b.Peek(domain.SideBuy)
	if !head.Remaining.Equal(mustAmount(t, "5")) {
		t.Fatalf("book order mutated via snapshot: got Remaining=%s", head.Remaining)
	}
}

// TestPeek_InvalidSide returns !ok, not an error.
func TestPeek_InvalidSide(t *testing.T) {
	b := NewBook(testSymbol)
	if _, ok := b.Peek(domain.SideUnknown); ok {
		t.Fatalf("Peek(Unknown) should return !ok")
	}
}

// BenchmarkAdd measures throughput of Add on a book that grows to 10k
// distinct price levels. The intent is regression tracking, not a
// microbenchmark crown.
func BenchmarkAdd(b *testing.B) {
	bk := NewBook(testSymbol)
	basePrice, _ := money.FromUnits(1)
	qty, _ := money.FromUnits(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		price := money.FromRaw(basePrice.Raw() + int64(i))
		ord := &domain.Order{
			ID:        domain.OrderID(fmt.Sprintf("o%d", i)),
			Account:   "bench",
			Symbol:    testSymbol,
			Side:      domain.SideBuy,
			Price:     price,
			Quantity:  qty,
			Remaining: qty,
			Status:    domain.OrderStatusNew,
			TIF:       domain.TimeInForceGTC,
		}
		if err := bk.Add(ord); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCancel fills a book and then cancels every order.
func BenchmarkCancel(b *testing.B) {
	bk := NewBook(testSymbol)
	qty, _ := money.FromUnits(1)
	ids := make([]domain.OrderID, b.N)
	for i := 0; i < b.N; i++ {
		price := money.FromRaw(int64(i + 1))
		id := domain.OrderID(fmt.Sprintf("o%d", i))
		ids[i] = id
		ord := &domain.Order{
			ID:        id,
			Account:   "bench",
			Symbol:    testSymbol,
			Side:      domain.SideBuy,
			Price:     price,
			Quantity:  qty,
			Remaining: qty,
			Status:    domain.OrderStatusNew,
			TIF:       domain.TimeInForceGTC,
		}
		if err := bk.Add(ord); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := bk.Cancel(ids[i]); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPeek measures best-side lookup on a populated book.
func BenchmarkPeek(b *testing.B) {
	bk := NewBook(testSymbol)
	qty, _ := money.FromUnits(1)
	for i := 0; i < 1000; i++ {
		price := money.FromRaw(int64(i + 1))
		ord := &domain.Order{
			ID:        domain.OrderID(fmt.Sprintf("o%d", i)),
			Account:   "bench",
			Symbol:    testSymbol,
			Side:      domain.SideBuy,
			Price:     price,
			Quantity:  qty,
			Remaining: qty,
			Status:    domain.OrderStatusNew,
			TIF:       domain.TimeInForceGTC,
		}
		_ = bk.Add(ord)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = bk.BestBid()
	}
}
