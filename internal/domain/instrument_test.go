package domain

import (
	"errors"
	"testing"
)

// TestNewInstrument_Happy covers the nominal construction path.
func TestNewInstrument_Happy(t *testing.T) {
	t.Parallel()

	inst, err := NewInstrument("BTC/BRL", "BTC", "BRL")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if inst.Symbol != "BTC/BRL" {
		t.Errorf("symbol: got %s, want BTC/BRL", inst.Symbol)
	}
	if inst.Base != "BTC" {
		t.Errorf("base: got %s, want BTC", inst.Base)
	}
	if inst.Quote != "BRL" {
		t.Errorf("quote: got %s, want BRL", inst.Quote)
	}
}

// TestNewInstrument_Invalid is a table of every validation branch so a
// regression that relaxes a check (or removes one altogether) fails
// loudly.
func TestNewInstrument_Invalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		symbol  Symbol
		base    Asset
		quote   Asset
		wantErr error
	}{
		{"empty symbol", "", "BTC", "BRL", ErrInvalidInstrument},
		{"empty base", "BTC/BRL", "", "BRL", ErrInvalidInstrument},
		{"empty quote", "BTC/BRL", "BTC", "", ErrInvalidInstrument},
		{"base equals quote", "BTC/BTC", "BTC", "BTC", ErrInvalidInstrument},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewInstrument(c.symbol, c.base, c.quote)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
		})
	}
}
