package money

import (
	"errors"
	"math"
	"testing"
)

func TestNotional_HappyPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int64 // raw scaled
		qty     int64
		wantRaw int64
	}{
		{"one_times_one", scaleFactor, scaleFactor, scaleFactor}, // 1 * 1 = 1
		{"ten_times_two", 10 * scaleFactor, 2 * scaleFactor, 20 * scaleFactor},
		{"fraction_times_whole", 50_000_000 /* 0.5 */, 4 * scaleFactor, 2 * scaleFactor}, // 0.5 * 4 = 2
		{"btc_like", 50_000_00000000 /* 50k scaled */, 2_00000000 /* 2 scaled */, 100_000_00000000},
		{"penny_times_penny_truncates_to_zero", 1, 1, 0}, // 1e-8 * 1e-8 = 1e-16 → truncated
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Notional(FromRaw(tt.price), FromRaw(tt.qty))
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestNotional_Zeros(t *testing.T) {
	t.Parallel()

	// Both zero, price zero, qty zero — all must short-circuit to zero
	// without touching math/big (which is a nice allocation optimization
	// the test documents rather than enforces).
	for _, tc := range []struct{ p, q int64 }{
		{0, 0},
		{0, scaleFactor},
		{scaleFactor, 0},
		{0, math.MaxInt64},
		{math.MaxInt64, 0},
	} {
		got, err := Notional(FromRaw(tc.p), FromRaw(tc.q))
		if err != nil {
			t.Fatalf("p=%d q=%d err=%v", tc.p, tc.q, err)
		}
		if !got.IsZero() {
			t.Fatalf("p=%d q=%d raw=%d", tc.p, tc.q, got.Raw())
		}
	}
}

func TestNotional_SignsCombine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		p, q     int64
		wantSign int
	}{
		{"pos_pos", scaleFactor, scaleFactor, 1},
		{"neg_pos", -scaleFactor, scaleFactor, -1},
		{"pos_neg", scaleFactor, -scaleFactor, -1},
		{"neg_neg", -scaleFactor, -scaleFactor, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Notional(FromRaw(tt.p), FromRaw(tt.q))
			if err != nil {
				t.Fatalf("err: %v", err)
			}
			switch tt.wantSign {
			case 1:
				if !got.IsPositive() {
					t.Fatalf("want positive, got %d", got.Raw())
				}
			case -1:
				if !got.IsNegative() {
					t.Fatalf("want negative, got %d", got.Raw())
				}
			}
		})
	}
}

func TestNotional_TruncationTowardZero(t *testing.T) {
	t.Parallel()

	// Sub-unit positive: 3 * 1 = 3 raw, 3 / 1e8 truncates to 0.
	pos, err := Notional(FromRaw(3), FromRaw(1))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if pos.Raw() != 0 {
		t.Fatalf("positive truncation: want 0, got %d", pos.Raw())
	}

	// Sub-unit negative: -3 * 1 = -3 raw, -3 / 1e8 truncates to 0 (toward
	// zero, not floor which would be -1).
	neg, err := Notional(FromRaw(-3), FromRaw(1))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if neg.Raw() != 0 {
		t.Fatalf("negative truncation (toward zero): want 0, got %d", neg.Raw())
	}
}

func TestNotional_Overflow(t *testing.T) {
	t.Parallel()

	// Raw product of two very large positives, after division by 10^Scale,
	// still exceeds math.MaxInt64. Use inputs near MaxInt64 so the quotient
	// does not fit.
	_, err := Notional(FromRaw(math.MaxInt64), FromRaw(math.MaxInt64))
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}

	// Mixed signs also overflow symmetrically.
	_, err = Notional(FromRaw(math.MinInt64), FromRaw(math.MaxInt64))
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow (negative side), got %v", err)
	}
}

func TestNotional_NoOverflowOnExtremesWithSmallCounterpart(t *testing.T) {
	t.Parallel()

	// A huge price paired with a tiny quantity must not overflow because
	// the product comfortably fits once divided by 10^Scale.
	got, err := Notional(FromRaw(math.MaxInt64), FromRaw(1)) // 1e-8
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	// Expected: MaxInt64 * 1 / 1e8 = MaxInt64 / 1e8 (truncated).
	want := int64(math.MaxInt64) / scaleFactor
	if got.Raw() != want {
		t.Fatalf("raw = %d, want %d", got.Raw(), want)
	}
}

// TestNotional_ScaleAsymmetry exercises the case where price and qty live
// at very different magnitudes to ensure the big.Int intermediate handles
// it without over-allocating or rounding unexpectedly.
func TestNotional_ScaleAsymmetry(t *testing.T) {
	t.Parallel()

	// price = 100.00 (raw 1e10), qty = 0.00012345 (raw 12345)
	// product = 1e10 * 12345 = 1.2345e14, /1e8 = 1234500 raw = 0.01234500
	price := FromRaw(100 * scaleFactor)
	qty := FromRaw(12345)
	got, err := Notional(price, qty)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got.Raw() != 1_234_500 {
		t.Fatalf("raw = %d, want 1234500", got.Raw())
	}
}
