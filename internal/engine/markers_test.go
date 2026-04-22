package engine

import (
	"testing"

	"github.com/cMarianno/clob/internal/domain"
)

// TestMarkers exists to exercise the unexported marker methods on
// the sealed Event and Command interfaces. These methods carry no
// behaviour — they exist only to make the type system enforce
// exhaustive switches — but their presence matters, so we keep a
// trivial coverage test so a future refactor that accidentally
// removes them fails CI.
func TestMarkers_Commands(t *testing.T) {
	cmds := []Command{
		placeCmd{},
		cancelCmd{},
		creditCmd{},
		debitCmd{},
		balanceCmd{},
		bookCmd{},
		ordersByAccountCmd{},
		tradesCmd{},
		tradesByAccountCmd{},
	}
	// Invoke isCommand through the interface method-table for cover.
	for _, c := range cmds {
		c.isCommand()
	}
}

func TestMarkers_Events(t *testing.T) {
	evs := []Event{
		OrderPlaced{},
		OrderCanceled{},
		TradeExecuted{Trade: domain.Trade{}},
		OrderRejected{},
	}
	for _, e := range evs {
		e.isEvent()
	}
}
