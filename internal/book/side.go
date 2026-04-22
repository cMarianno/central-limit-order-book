package book

import (
	"container/heap"

	"github.com/cMarianno/clob/internal/money"
)

type sideDir uint8

const (
	maxHeap sideDir = iota // bids
	minHeap                // asks
)

type priceHeap struct {
	prices []money.Amount
	dir    sideDir
}

func (h *priceHeap) Len() int { return len(h.prices) }

func (h *priceHeap) Less(i, j int) bool {
	if h.dir == maxHeap {
		return h.prices[i].Cmp(h.prices[j]) > 0
	}
	return h.prices[i].Cmp(h.prices[j]) < 0
}

func (h *priceHeap) Swap(i, j int) {
	h.prices[i], h.prices[j] = h.prices[j], h.prices[i]
}

func (h *priceHeap) Push(x any) {
	h.prices = append(h.prices, x.(money.Amount))
}

func (h *priceHeap) Pop() any {
	n := len(h.prices)
	out := h.prices[n-1]
	h.prices = h.prices[:n-1]
	return out
}

type side struct {
	heap   priceHeap
	levels map[money.Amount]*priceLevel
}

func newSide(dir sideDir) *side {
	return &side{
		heap:   priceHeap{dir: dir},
		levels: make(map[money.Amount]*priceLevel),
	}
}

func (s *side) levelAt(price money.Amount) *priceLevel {
	if lvl, ok := s.levels[price]; ok {
		return lvl
	}
	lvl := newPriceLevel(price)
	s.levels[price] = lvl
	heap.Push(&s.heap, price)
	return lvl
}

// TODO: periodic purge when dead count exceeds threshold
func (s *side) purgeTop() {
	for s.heap.Len() > 0 {
		top := s.heap.prices[0]
		lvl, ok := s.levels[top]
		if !ok {
			heap.Pop(&s.heap)
			continue
		}
		if lvl.dead || lvl.isEmpty() {
			delete(s.levels, top)
			heap.Pop(&s.heap)
			continue
		}
		return
	}
}

func (s *side) top() *priceLevel {
	s.purgeTop()
	if s.heap.Len() == 0 {
		return nil
	}
	return s.levels[s.heap.prices[0]]
}

// removeLevel drops lvl from the map; purgeTop evicts from the heap lazily.
func (s *side) removeLevel(lvl *priceLevel) {
	lvl.dead = true
	delete(s.levels, lvl.price)
}

func (s *side) isEmpty() bool {
	s.purgeTop()
	return s.heap.Len() == 0
}
