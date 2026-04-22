package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/domain"
)

// --- Clock tests -------------------------------------------------

func TestSystemClock_NowReturnsNonZero(t *testing.T) {
	c := SystemClock{}
	if c.Now().IsZero() {
		t.Errorf("SystemClock.Now returned zero time")
	}
}

func TestFixedClock_Advances(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := NewFixedClock(start, time.Second)
	first := c.Now()
	second := c.Now()
	if !first.Equal(start) {
		t.Errorf("first: expected %v, got %v", start, first)
	}
	if !second.Equal(start.Add(time.Second)) {
		t.Errorf("second: expected %v, got %v", start.Add(time.Second), second)
	}
}

func TestFixedClock_SetAndPeek(t *testing.T) {
	c := NewFixedClock(time.Unix(0, 0), 0)
	target := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	c.Set(target)
	if !c.Peek().Equal(target) {
		t.Errorf("Peek after Set: expected %v, got %v", target, c.Peek())
	}
	if !c.Now().Equal(target) {
		t.Errorf("Now after Set (zero step): expected %v, got %v", target, c.Now())
	}
}

// --- IDGen tests -------------------------------------------------

func TestSequentialIDGen_Defaults(t *testing.T) {
	g := NewSequentialIDGen("", "")
	if g.NewOrderID() != domain.OrderID("order-1") {
		t.Errorf("first order id: got %s", g.NewOrderID())
	}
	if g.NewTradeID() != domain.TradeID("trade-1") {
		t.Errorf("first trade id")
	}
}

func TestSequentialIDGen_CustomPrefix(t *testing.T) {
	g := NewSequentialIDGen("o", "t")
	if got, want := g.NewOrderID(), domain.OrderID("o-1"); got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
	if got, want := g.NewTradeID(), domain.TradeID("t-1"); got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
	// Order counter independent from trade counter.
	if got, want := g.NewOrderID(), domain.OrderID("o-2"); got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}

func TestRandomIDGen_ProducesDistinctIDs(t *testing.T) {
	g := NewRandomIDGen("", "")
	seen := make(map[domain.OrderID]struct{})
	for i := 0; i < 100; i++ {
		id := g.NewOrderID()
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id: %s", id)
		}
		seen[id] = struct{}{}
		if !strings.HasPrefix(string(id), "ord-") {
			t.Errorf("id %s does not have ord- prefix", id)
		}
	}
	tid := g.NewTradeID()
	if !strings.HasPrefix(string(tid), "trd-") {
		t.Errorf("trade id %s does not have trd- prefix", tid)
	}
}

func TestRandomIDGen_CustomPrefix(t *testing.T) {
	g := NewRandomIDGen("ox", "tx")
	oid := g.NewOrderID()
	tid := g.NewTradeID()
	if !strings.HasPrefix(string(oid), "ox-") {
		t.Errorf("order id: %s", oid)
	}
	if !strings.HasPrefix(string(tid), "tx-") {
		t.Errorf("trade id: %s", tid)
	}
}

// --- Instruments tests -------------------------------------------

func TestInstruments_Register_Duplicate_Idempotent(t *testing.T) {
	r := NewInMemoryInstruments()
	if err := r.Register(symbolBTCBRL, assetBTC, assetBRL); err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := r.Register(symbolBTCBRL, assetBTC, assetBRL); err != nil {
		t.Errorf("duplicate identical registration should be idempotent, got %v", err)
	}
}

func TestInstruments_Register_Conflict(t *testing.T) {
	r := NewInMemoryInstruments()
	if err := r.Register(symbolBTCBRL, assetBTC, assetBRL); err != nil {
		t.Fatalf("first: %v", err)
	}
	err := r.Register(symbolBTCBRL, "USD", "BRL")
	if err == nil {
		t.Errorf("expected conflict error, got nil")
	}
}

func TestInstruments_Register_Invalid(t *testing.T) {
	r := NewInMemoryInstruments()
	if err := r.Register("", "A", "B"); err == nil {
		t.Errorf("empty symbol should fail")
	}
	if err := r.Register(symbolBTCBRL, "A", "A"); err == nil {
		t.Errorf("same base=quote should fail")
	}
}

func TestInstruments_Lookup_Unknown(t *testing.T) {
	r := NewInMemoryInstruments()
	_, ok := r.Lookup("NOPE")
	if ok {
		t.Errorf("expected not-found for unknown symbol")
	}
}

func TestInstruments_List(t *testing.T) {
	r := NewInMemoryInstruments()
	r.MustRegister("A/B", "A", "B")
	r.MustRegister("C/D", "C", "D")
	list := r.List()
	if len(list) != 2 {
		t.Errorf("expected 2 instruments, got %d", len(list))
	}
}

func TestInstruments_MustRegister_Panics(t *testing.T) {
	r := NewInMemoryInstruments()
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic on invalid register")
		}
	}()
	r.MustRegister("", "A", "B")
}

// --- Events tests ------------------------------------------------

func TestEvents_Timestamps(t *testing.T) {
	now := time.Now()
	trade := domain.Trade{ExecutedAt: now}
	cases := []struct {
		name string
		ev   Event
		want time.Time
	}{
		{"OrderPlaced", OrderPlaced{At: now}, now},
		{"OrderCanceled", OrderCanceled{At: now}, now},
		{"TradeExecuted", TradeExecuted{Trade: trade}, now},
		{"OrderRejected", OrderRejected{At: now}, now},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.ev.Timestamp(); !got.Equal(c.want) {
				t.Errorf("expected %v, got %v", c.want, got)
			}
		})
	}
}

func TestEvents_StreamedOnPlaceAndTrade(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(bob, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)

	evs := h.drainEvents(100 * time.Millisecond)
	counts := eventTypeCounts(evs)
	// We expect at least: 2 OrderPlaced (one per place) + 1 TradeExecuted.
	if counts["engine.OrderPlaced"] < 2 {
		t.Errorf("expected >=2 OrderPlaced, got %+v", counts)
	}
	if counts["engine.TradeExecuted"] < 1 {
		t.Errorf("expected >=1 TradeExecuted, got %+v", counts)
	}
}

func TestEvents_OrderCanceled_Emitted(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	_ = h.drainEvents(50 * time.Millisecond) // flush place events
	h.cancel(buy.OrderID)
	evs := h.drainEvents(100 * time.Millisecond)
	counts := eventTypeCounts(evs)
	if counts["engine.OrderCanceled"] < 1 {
		t.Errorf("expected >=1 OrderCanceled, got %+v", counts)
	}
}

func TestEvents_OrderRejected_OnFOKFail(t *testing.T) {
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "500000")
	_ = h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceFOK)

	evs := h.drainEvents(100 * time.Millisecond)
	counts := eventTypeCounts(evs)
	if counts["engine.OrderRejected"] < 1 {
		t.Errorf("expected >=1 OrderRejected, got %+v (counts: %+v)", evs, counts)
	}
}

// --- Helper functions on engine.go ---

func TestTailCopy(t *testing.T) {
	base := []domain.Trade{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	cases := []struct {
		name  string
		limit int
		want  []string
	}{
		{"all", 0, []string{"1", "2", "3"}},
		{"negative", -5, []string{"1", "2", "3"}},
		{"two", 2, []string{"2", "3"}},
		{"one", 1, []string{"3"}},
		{"more than len", 10, []string{"1", "2", "3"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := tailCopy(base, c.limit)
			if len(got) != len(c.want) {
				t.Fatalf("expected %d, got %d: %+v", len(c.want), len(got), got)
			}
			for i := range got {
				if string(got[i].ID) != c.want[i] {
					t.Errorf("at %d: expected %s, got %s", i, c.want[i], got[i].ID)
				}
			}
		})
	}
}

func TestTailCopy_EmptyInput(t *testing.T) {
	got := tailCopy(nil, 0)
	if got == nil {
		t.Errorf("expected non-nil, got nil")
	}
	if len(got) != 0 {
		t.Errorf("expected empty, got %d", len(got))
	}
}

func TestOptions_ClampNegative(t *testing.T) {
	// With*Buffer clamps to 1 for non-positive; verify by
	// constructing an Engine with -5 and observing that it still
	// functions (channels have at least 1 slot).
	h := newTestHarness(t, WithCommandBuffer(-5), WithEventBuffer(-10))
	if err := h.engine.Credit(h.ctx, alice, assetBRL, mustAmount(t, "1")); err != nil {
		t.Errorf("credit with clamped buffers failed: %v", err)
	}
}

func TestOptions_NilInjections_NoOp(t *testing.T) {
	// Nil options are no-ops; defaults stay in place.
	h := newTestHarness(t, WithClock(nil), WithIDGen(nil), WithLogger(nil))
	if h.engine.clock == nil {
		t.Errorf("clock became nil")
	}
	if h.engine.idgen == nil {
		t.Errorf("idgen became nil")
	}
	if h.engine.logger == nil {
		t.Errorf("logger became nil")
	}
}

// testFormatEvent shows that %T classification used by eventTypeCounts
// matches the canonical import path, protecting renames.
func TestEvents_TypeFormat(t *testing.T) {
	want := "engine.OrderPlaced"
	got := fmt.Sprintf("%T", OrderPlaced{})
	if got != want {
		t.Errorf("type string changed: expected %s, got %s", want, got)
	}
}
