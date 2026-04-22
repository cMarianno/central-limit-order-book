package domain

import "testing"

// TestIsEmpty covers the IsEmpty method on every typed-string ID. The
// contract is trivial but worth pinning: empty string => true; any
// non-empty value => false. A table keeps the five types aligned.
func TestIsEmpty(t *testing.T) {
	t.Parallel()

	t.Run("OrderID", func(t *testing.T) {
		if !OrderID("").IsEmpty() {
			t.Fatalf("empty OrderID should be empty")
		}
		if OrderID("o-1").IsEmpty() {
			t.Fatalf("non-empty OrderID should not be empty")
		}
	})

	t.Run("AccountID", func(t *testing.T) {
		if !AccountID("").IsEmpty() {
			t.Fatalf("empty AccountID should be empty")
		}
		if AccountID("alice").IsEmpty() {
			t.Fatalf("non-empty AccountID should not be empty")
		}
	})

	t.Run("TradeID", func(t *testing.T) {
		if !TradeID("").IsEmpty() {
			t.Fatalf("empty TradeID should be empty")
		}
		if TradeID("t-1").IsEmpty() {
			t.Fatalf("non-empty TradeID should not be empty")
		}
	})

	t.Run("Symbol", func(t *testing.T) {
		if !Symbol("").IsEmpty() {
			t.Fatalf("empty Symbol should be empty")
		}
		if Symbol("BTC/BRL").IsEmpty() {
			t.Fatalf("non-empty Symbol should not be empty")
		}
	})

	t.Run("Asset", func(t *testing.T) {
		if !Asset("").IsEmpty() {
			t.Fatalf("empty Asset should be empty")
		}
		if Asset("BTC").IsEmpty() {
			t.Fatalf("non-empty Asset should not be empty")
		}
	})
}
