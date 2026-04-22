package engine

import (
	"fmt"
	"sync"

	"github.com/cMarianno/clob/internal/domain"
)

// Instruments resolves a Symbol to its legs; unknown symbols return ok=false.
type Instruments interface {
	Lookup(sym domain.Symbol) (domain.Instrument, bool)
}

type InMemoryInstruments struct {
	mu    sync.RWMutex
	items map[domain.Symbol]domain.Instrument
}

func NewInMemoryInstruments() *InMemoryInstruments {
	return &InMemoryInstruments{
		items: make(map[domain.Symbol]domain.Instrument),
	}
}

// Register is idempotent for identical legs; conflicting legs are an error.
func (r *InMemoryInstruments) Register(sym domain.Symbol, base, quote domain.Asset) error {
	inst, err := domain.NewInstrument(sym, base, quote)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.items[sym]; ok {
		if existing != inst {
			return fmt.Errorf("engine: instrument %s already registered with different legs", sym)
		}
		return nil
	}
	r.items[sym] = inst
	return nil
}

func (r *InMemoryInstruments) MustRegister(sym domain.Symbol, base, quote domain.Asset) {
	if err := r.Register(sym, base, quote); err != nil {
		panic(err)
	}
}

func (r *InMemoryInstruments) Lookup(sym domain.Symbol) (domain.Instrument, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	inst, ok := r.items[sym]
	return inst, ok
}

func (r *InMemoryInstruments) List() []domain.Instrument {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.Instrument, 0, len(r.items))
	for _, inst := range r.items {
		out = append(out, inst)
	}
	return out
}
