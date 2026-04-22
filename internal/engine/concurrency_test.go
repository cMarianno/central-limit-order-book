package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/domain"
)

func TestConcurrency_Run_SerializesCommands(t *testing.T) {
	// Spawn many goroutines each submitting a Credit through the
	// actor. If the actor did not serialize, we would see an
	// arithmetic race on the ledger. With serialization, the final
	// total must equal the sum of every submitted credit.
	h := newTestHarness(t)

	const workers = 8
	const perWorker = 25
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				if err := h.engine.Credit(h.ctx, alice, assetBRL, mustAmount(t, "1")); err != nil {
					t.Errorf("credit: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	total := int64(workers * perWorker)
	bal := h.balance(alice, assetBRL)
	expected := mustAmount(t, fmt.Sprintf("%d", total))
	assertAmount(t, "alice BRL total", expected, bal.Total)
}

func TestConcurrency_Shutdown_ViaContext(t *testing.T) {
	accs := account.NewManager()
	insts := NewInMemoryInstruments()
	insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	e := New(accs, insts,
		WithClock(NewFixedClock(time.Now(), time.Second)),
		WithIDGen(NewSequentialIDGen("ord", "trd")),
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()

	// Give the loop a moment to enter select.
	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("engine did not exit after context cancel")
	}

	// Events channel must be closed.
	select {
	case _, ok := <-e.Events():
		if ok {
			// Could still have events in buffer; drain until closed.
			for {
				_, ok := <-e.Events()
				if !ok {
					return
				}
			}
		}
	case <-time.After(200 * time.Millisecond):
		t.Errorf("events channel not closed after Run exit")
	}
}

func TestConcurrency_CommandAfterShutdown_ReturnsStopped(t *testing.T) {
	accs := account.NewManager()
	insts := NewInMemoryInstruments()
	insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	e := New(accs, insts,
		WithClock(NewFixedClock(time.Now(), time.Second)),
		WithIDGen(NewSequentialIDGen("ord", "trd")),
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = e.Run(ctx)
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	cancel()
	<-done

	// Post-shutdown PlaceOrder should yield ErrEngineStopped.
	_, err := e.PlaceOrder(context.Background(),
		alice, symbolBTCBRL, domain.SideBuy,
		mustAmount(t, "1"), mustAmount(t, "1"), domain.TimeInForceGTC)
	if !errors.Is(err, ErrEngineStopped) {
		t.Errorf("expected ErrEngineStopped, got %v", err)
	}
}

func TestConcurrency_Events_NonBlocking(t *testing.T) {
	// Use a tiny event buffer. Fire enough place/cancel operations
	// to overflow it several times. The matcher must not block on
	// events; all commands must complete even though the events
	// channel is never drained.
	accs := account.NewManager()
	insts := NewInMemoryInstruments()
	insts.MustRegister(symbolBTCBRL, assetBTC, assetBRL)
	e := New(accs, insts,
		WithClock(NewFixedClock(time.Now(), time.Microsecond)),
		WithIDGen(NewSequentialIDGen("ord", "trd")),
		WithEventBuffer(1),
		WithCommandBuffer(4),
	)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = e.Run(ctx) }()

	// Seed Alice with enough BRL for many small buys.
	if err := e.Credit(ctx, alice, assetBRL, mustAmount(t, "100000")); err != nil {
		t.Fatalf("credit: %v", err)
	}

	const n = 100
	start := time.Now()
	for i := 0; i < n; i++ {
		res, err := e.PlaceOrder(ctx, alice, symbolBTCBRL,
			domain.SideBuy, mustAmount(t, "1"), mustAmount(t, "0.00000001"),
			domain.TimeInForceGTC)
		if err != nil {
			t.Fatalf("place %d: %v", i, err)
		}
		if _, err := e.CancelOrder(ctx, res.OrderID); err != nil {
			t.Fatalf("cancel %d: %v", i, err)
		}
	}
	elapsed := time.Since(start)
	if elapsed > 5*time.Second {
		t.Errorf("engine appears blocked on events: %d place/cancel pairs took %v", n, elapsed)
	}
}

func TestConcurrency_MultipleReaders_ConsistentSnapshots(t *testing.T) {
	// While a writer streams placements, readers query balance and
	// book snapshots. With the actor model, every snapshot is
	// serialized; the race detector should stay silent.
	h := newTestHarness(t)
	h.mustCredit(alice, assetBRL, "1000000")
	h.mustCredit(alice, assetBTC, "5")

	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()

	var stopped atomic.Bool
	var wg sync.WaitGroup

	// Writer.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; !stopped.Load(); i++ {
			side := domain.SideBuy
			if i%2 == 0 {
				side = domain.SideSell
			}
			_, err := h.engine.PlaceOrder(ctx, alice, symbolBTCBRL, side,
				mustAmount(t, "500000"), mustAmount(t, "0.0001"), domain.TimeInForceGTC)
			if err != nil && !errors.Is(err, ErrEngineStopped) {
				return
			}
		}
	}()

	// Readers.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stopped.Load() {
				_, _ = h.engine.BookSnapshot(ctx, symbolBTCBRL, 0)
				_, _ = h.engine.Balance(ctx, alice)
			}
		}()
	}

	time.Sleep(50 * time.Millisecond)
	stopped.Store(true)
	wg.Wait()
}
