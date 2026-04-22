package book

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/money"
)

// assertInvariants is the central book-health check, shared by
// deterministic tests and the randomised stress test. It walks every
// resting structure and verifies.
func assertInvariants(t *testing.T, b *Book) {
	t.Helper()

	walked := 0
	checkSide := func(s *side, dir sideDir) {
		seenInHeap := make(map[money.Amount]int, len(s.heap.prices))
		for _, p := range s.heap.prices {
			seenInHeap[p]++
		}
		// Every live map key should appear exactly once in the heap.
		for price, lvl := range s.levels {
			if lvl.dead {
				t.Fatalf("invariant: dead level still present in levels map at price %s", price)
			}
			if lvl.orders.Len() == 0 {
				t.Fatalf("invariant: live level with zero orders at price %s", price)
			}
			if count, ok := seenInHeap[price]; !ok || count == 0 {
				t.Fatalf("invariant: live level at %s missing from heap", price)
			}

			// aggQty == sum(Remaining)
			var sum money.Amount
			for el := lvl.orders.Front(); el != nil; el = el.Next() {
				ord := el.Value.(*domain.Order)
				next, err := sum.Add(ord.Remaining)
				if err != nil {
					t.Fatalf("invariant: aggQty sum overflow at %s: %v", price, err)
				}
				sum = next
			}
			if !sum.Equal(lvl.aggQty) {
				t.Fatalf("invariant: aggQty at %s = %s, walked sum = %s", price, lvl.aggQty, sum)
			}

			for el := lvl.orders.Front(); el != nil; el = el.Next() {
				ord := el.Value.(*domain.Order)
				loc, ok := b.index[ord.ID]
				if !ok {
					t.Fatalf("invariant: order %s in level %s missing from index", ord.ID, price)
				}
				if loc.element != el {
					t.Fatalf("invariant: index element for %s points elsewhere", ord.ID)
				}
				if loc.level != lvl {
					t.Fatalf("invariant: index level for %s points to wrong level", ord.ID)
				}
				walked++
			}
		}

		var extreme *money.Amount
		for price, lvl := range s.levels {
			if lvl.dead || lvl.isEmpty() {
				continue
			}
			p := price
			if extreme == nil {
				extreme = &p
				continue
			}
			if dir == maxHeap && p.Cmp(*extreme) > 0 {
				extreme = &p
			} else if dir == minHeap && p.Cmp(*extreme) < 0 {
				extreme = &p
			}
		}
		top := s.top()
		if extreme == nil {
			if top != nil {
				t.Fatalf("invariant: side.top() = %s but no live level exists", top.price)
			}
		} else {
			if top == nil {
				t.Fatalf("invariant: expected top %s, got empty side", *extreme)
			}
			if !top.price.Equal(*extreme) {
				t.Fatalf("invariant: top = %s, computed extreme = %s", top.price, *extreme)
			}
		}
	}

	checkSide(b.bids, maxHeap)
	checkSide(b.asks, minHeap)

	if walked != len(b.index) {
		t.Fatalf("invariant: walked %d orders, index holds %d", walked, len(b.index))
	}
}

// TestInvariants_FIFOPreservedThreeOrders adds three orders at the
// same price and asserts that Peek / RemoveTop honour insertion order
// after every step.
func TestInvariants_FIFOPreservedThreeOrders(t *testing.T) {
	b := NewBook(testSymbol)
	ids := []string{"one", "two", "three", "four", "five"}
	for _, id := range ids {
		if err := b.Add(newOrder(t, id, "A", testSymbol, domain.SideBuy, "100", "1")); err != nil {
			t.Fatal(err)
		}
	}
	assertInvariants(t, b)

	for _, want := range ids {
		head, _ := b.Peek(domain.SideBuy)
		if string(head.ID) != want {
			t.Fatalf("FIFO: want %s got %s", want, head.ID)
		}
		if _, err := b.RemoveTop(domain.SideBuy); err != nil {
			t.Fatal(err)
		}
		assertInvariants(t, b)
	}
}

// TestInvariants_MixedOps runs a handcrafted sequence (place, cancel,
// reduce, remove-top) and asserts invariants after every step. A
// regression here is surfaced immediately at the offending line.
func TestInvariants_MixedOps(t *testing.T) {
	b := NewBook(testSymbol)

	// Setup: build a small ladder on both sides.
	add := func(id, acc string, side domain.Side, price, qty string) {
		if err := b.Add(newOrder(t, id, acc, testSymbol, side, price, qty)); err != nil {
			t.Fatalf("add %s: %v", id, err)
		}
		assertInvariants(t, b)
	}
	add("b1", "A", domain.SideBuy, "100", "2")
	add("b2", "B", domain.SideBuy, "100", "3")
	add("b3", "A", domain.SideBuy, "101", "5")
	add("a1", "C", domain.SideSell, "110", "4")
	add("a2", "D", domain.SideSell, "109", "1")

	// Cancel a middle order: level 100 should keep its FIFO of b1 only.
	if _, err := b.Cancel("b2"); err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, b)

	// Reduce the ask top by a partial fill.
	if err := b.ReduceTop(domain.SideSell, mustAmount(t, "1")); err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, b)

	// Fully consume the remaining at 109: a2 is gone, top is 110.
	// Wait — after the partial above, a2's Remaining was 0 already
	// (we filled 1 out of 1). So RemoveTop will pull a1 @ 110.
	head, ok := b.Peek(domain.SideSell)
	if !ok || head.ID != "a1" {
		t.Fatalf("expected a1 on top of asks, got %v", head)
	}

	// Cancel the top bid level, expose the next.
	if _, err := b.Cancel("b3"); err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, b)
	p, _, _ := b.BestBid()
	if !p.Equal(mustAmount(t, "100")) {
		t.Fatalf("BestBid after cancel: want 100 got %s", p)
	}
}

// TestInvariants_Random stresses the book with a long random sequence
// of Add / Cancel / ReduceTop / RemoveTop and checks invariants after
// every operation. Deterministic seed so failures are reproducible.
//
// The test deliberately exercises both sides and both kinds of draining
// (cancel-last-at-level, reduce-to-zero) so the lazy-deletion paths are
// covered under load.
func TestInvariants_Random(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	b := NewBook(testSymbol)
	// activeIDs holds every resting order id so Cancel picks from a
	// valid population. The slice is a multiset: adding always appends,
	// removing swaps-and-pops to keep it O(1).
	var activeIDs []domain.OrderID

	remove := func(i int) {
		activeIDs[i] = activeIDs[len(activeIDs)-1]
		activeIDs = activeIDs[:len(activeIDs)-1]
	}

	const ops = 500
	idCounter := 0
	for step := 0; step < ops; step++ {
		op := r.Intn(4)
		switch op {
		case 0: // Add
			idCounter++
			id := domain.OrderID(fmt.Sprintf("o%d", idCounter))
			side := domain.SideBuy
			if r.Intn(2) == 0 {
				side = domain.SideSell
			}
			priceRaw := int64(90_00000000 + r.Intn(20)*100000000) // prices 90..109
			qtyRaw := int64((r.Intn(10) + 1) * 100000000)         // qty 1..10
			ord := &domain.Order{
				ID:        id,
				Account:   domain.AccountID(fmt.Sprintf("acc%d", r.Intn(5))),
				Symbol:    testSymbol,
				Side:      side,
				Price:     money.FromRaw(priceRaw),
				Quantity:  money.FromRaw(qtyRaw),
				Remaining: money.FromRaw(qtyRaw),
				Status:    domain.OrderStatusNew,
				TIF:       domain.TimeInForceGTC,
			}
			if err := b.Add(ord); err != nil {
				t.Fatalf("step %d add: %v", step, err)
			}
			activeIDs = append(activeIDs, id)

		case 1: // Cancel
			if len(activeIDs) == 0 {
				continue
			}
			i := r.Intn(len(activeIDs))
			id := activeIDs[i]
			if _, err := b.Cancel(id); err != nil {
				t.Fatalf("step %d cancel %s: %v", step, id, err)
			}
			remove(i)

		case 2: // ReduceTop
			// Pick a side; try to reduce by 1 unit if the side is not
			// empty. A partial fill may either zero out the head
			// (which also drops it from the index) or leave it on.
			side := domain.SideBuy
			if r.Intn(2) == 0 {
				side = domain.SideSell
			}
			head, ok := b.Peek(side)
			if !ok {
				continue
			}
			// Choose a delta between 1 and head.Remaining.
			maxUnits := head.Remaining.Raw() / 100000000
			if maxUnits < 1 {
				maxUnits = 1
			}
			units := int64(r.Intn(int(maxUnits))) + 1
			delta := money.FromRaw(units * 100000000)
			before := head.Remaining
			if err := b.ReduceTop(side, delta); err != nil {
				t.Fatalf("step %d reduce: %v (head=%s delta=%s)", step, err, before, delta)
			}
			// If it zeroed out, evict from activeIDs.
			if _, stillIn := b.index[head.ID]; !stillIn {
				for i, id := range activeIDs {
					if id == head.ID {
						remove(i)
						break
					}
				}
			}

		case 3: // RemoveTop
			side := domain.SideBuy
			if r.Intn(2) == 0 {
				side = domain.SideSell
			}
			if _, ok := b.Peek(side); !ok {
				continue
			}
			removed, err := b.RemoveTop(side)
			if err != nil {
				t.Fatalf("step %d remove-top: %v", step, err)
			}
			for i, id := range activeIDs {
				if id == removed.ID {
					remove(i)
					break
				}
			}
		}

		assertInvariants(t, b)
	}

	// Drain: cancel everything and ensure we land on an empty book.
	for len(activeIDs) > 0 {
		id := activeIDs[0]
		if _, err := b.Cancel(id); err != nil {
			t.Fatalf("drain cancel %s: %v", id, err)
		}
		remove(0)
		assertInvariants(t, b)
	}
	if b.Len() != 0 {
		t.Fatalf("post-drain Len: want 0 got %d", b.Len())
	}
	if !b.bids.isEmpty() || !b.asks.isEmpty() {
		t.Fatalf("post-drain sides should be empty")
	}
}
