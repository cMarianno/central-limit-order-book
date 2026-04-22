package money

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"strings"
	"testing"
)

func TestAmount_FromUnits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		units   int64
		wantRaw int64
		wantErr error
	}{
		{"zero", 0, 0, nil},
		{"positive_one", 1, scaleFactor, nil},
		{"negative_one", -1, -scaleFactor, nil},
		{"max_safe", math.MaxInt64 / scaleFactor, (math.MaxInt64 / scaleFactor) * scaleFactor, nil},
		{"min_safe", math.MinInt64 / scaleFactor, (math.MinInt64 / scaleFactor) * scaleFactor, nil},
		{"overflow_positive", math.MaxInt64/scaleFactor + 1, 0, ErrOverflow},
		{"overflow_negative", math.MinInt64/scaleFactor - 1, 0, ErrOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FromUnits(tt.units)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_FromRaw(t *testing.T) {
	t.Parallel()
	a := FromRaw(123456789)
	if a.Raw() != 123456789 {
		t.Fatalf("raw = %d, want 123456789", a.Raw())
	}
}

func TestAmount_Parse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		wantRaw int64
		wantErr error
	}{
		{"zero_integer", "0", 0, nil},
		{"zero_decimal", "0.00000000", 0, nil},
		{"positive_integer", "42", 42 * scaleFactor, nil},
		{"positive_decimal", "1.5", 150_000_000, nil},
		{"explicit_plus_sign", "+3.14", 314_000_000, nil},
		{"negative", "-0.00000001", -1, nil},
		{"negative_big", "-500000.5", -50000050000000, nil},
		{"all_scale_digits", "0.12345678", 12345678, nil},
		{"padding_fraction", "1.1", 110_000_000, nil},
		{"max_int64_raw", "92233720368.54775807", math.MaxInt64, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_Parse_Rejects(t *testing.T) {
	t.Parallel()

	bad := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"only_sign", "-"},
		{"only_plus", "+"},
		{"space", " 1"},
		{"trailing_space", "1 "},
		{"letters", "abc"},
		{"two_dots", "1.2.3"},
		{"dot_only", "."},
		{"leading_dot", ".5"},
		{"trailing_dot", "5."},
		{"exponent", "1e5"},
		{"underscore", "1_000"},
		{"thousands_separator", "1,000"},
		{"fraction_too_long", "0.123456789"}, // 9 > Scale=8
		{"sign_inside", "1-2"},
	}
	for _, tt := range bad {
		t.Run("TestAmount_Parse_RejectsBadSyntax/"+tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := Parse(tt.in); !errors.Is(err, ErrParse) {
				t.Fatalf("want ErrParse for %q, got %v", tt.in, err)
			}
		})
	}
}

func TestAmount_Parse_RejectsNegative(t *testing.T) {
	t.Parallel()
	// Package permits negatives; this test documents that Parse does not
	// itself forbid them and that ErrNegative is reserved for callers.
	got, err := Parse("-1.00")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !got.IsNegative() {
		t.Fatalf("want negative")
	}
}

func TestAmount_Parse_Overflow(t *testing.T) {
	t.Parallel()
	// Exceeds math.MaxInt64 once scaled.
	_, err := Parse("99999999999.99999999")
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestAmount_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  int64
		want string
	}{
		{"zero", 0, "0.00000000"},
		{"one_unit", scaleFactor, "1.00000000"},
		{"smallest_positive", 1, "0.00000001"},
		{"smallest_negative", -1, "-0.00000001"},
		{"max_int64", math.MaxInt64, "92233720368.54775807"},
		{"min_int64", math.MinInt64, "-92233720368.54775808"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := FromRaw(tt.raw).String()
			if got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAmount_RoundTrip_KnownValues(t *testing.T) {
	t.Parallel()
	values := []int64{
		0, 1, -1, scaleFactor, -scaleFactor,
		math.MaxInt64, math.MinInt64,
		123456789, -987654321,
	}
	for _, raw := range values {
		a := FromRaw(raw)
		parsed, err := Parse(a.String())
		if err != nil {
			t.Fatalf("Parse(%q) err: %v", a.String(), err)
		}
		if !parsed.Equal(a) {
			t.Fatalf("round-trip mismatch: %d -> %q -> %d", raw, a.String(), parsed.Raw())
		}
	}
}

// TestAmount_RoundTrip_Property is a lightweight property check: for a
// batch of pseudo-random int64 raw values, Parse(a.String()) must equal a.
// Seeded for determinism so failures reproduce.
func TestAmount_RoundTrip_Property(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(0xC10B))
	const iterations = 1000
	for i := 0; i < iterations; i++ {
		raw := r.Int63()
		if r.Intn(2) == 0 {
			raw = -raw
		}
		a := FromRaw(raw)
		got, err := Parse(a.String())
		if err != nil {
			t.Fatalf("iter %d: Parse(%q) err: %v", i, a.String(), err)
		}
		if !got.Equal(a) {
			t.Fatalf("iter %d: %d -> %q -> %d", i, raw, a.String(), got.Raw())
		}
	}
}

func TestAmount_Add(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		a, b    int64
		wantRaw int64
		wantErr error
	}{
		{"zero_zero", 0, 0, 0, nil},
		{"positive_positive", 10, 20, 30, nil},
		{"negative_negative", -10, -20, -30, nil},
		{"positive_negative", 10, -4, 6, nil},
		{"overflow_positive", math.MaxInt64, 1, 0, ErrOverflow},
		{"overflow_negative", math.MinInt64, -1, 0, ErrOverflow},
		{"max_plus_min_is_minus_one", math.MaxInt64, math.MinInt64, -1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FromRaw(tt.a).Add(FromRaw(tt.b))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_Sub(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		a, b    int64
		wantRaw int64
		wantErr error
	}{
		{"zero_zero", 0, 0, 0, nil},
		{"positive_positive", 30, 10, 20, nil},
		{"negative_negative", -10, -4, -6, nil},
		{"crosses_sign", 5, 10, -5, nil},
		{"overflow_positive", math.MaxInt64, -1, 0, ErrOverflow},
		{"overflow_negative", math.MinInt64, 1, 0, ErrOverflow},
		{"min_minus_min_is_zero", math.MinInt64, math.MinInt64, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FromRaw(tt.a).Sub(FromRaw(tt.b))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_Neg(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     int64
		wantRaw int64
		wantErr error
	}{
		{"zero", 0, 0, nil},
		{"positive", 42, -42, nil},
		{"negative", -42, 42, nil},
		{"min_int64_overflows", math.MinInt64, 0, ErrOverflow},
		{"max_int64", math.MaxInt64, -math.MaxInt64, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FromRaw(tt.raw).Neg()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_MulInt64(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw, k  int64
		wantRaw int64
		wantErr error
	}{
		{"zero_times_anything", 0, 999, 0, nil},
		{"anything_times_zero", 999, 0, 0, nil},
		{"positive_times_positive", 5, 3, 15, nil},
		{"negative_times_positive", -5, 3, -15, nil},
		{"negative_times_negative", -5, -3, 15, nil},
		{"overflow_positive", math.MaxInt64/2 + 1, 2, 0, ErrOverflow},
		{"overflow_negative", math.MinInt64/2 - 1, 2, 0, ErrOverflow},
		{"min_int64_k_blocks", 1, math.MinInt64, 0, ErrOverflow},
		{"min_int64_raw_blocks", math.MinInt64, 1, 0, ErrOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FromRaw(tt.raw).MulInt64(tt.k)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got.Raw() != tt.wantRaw {
				t.Fatalf("raw = %d, want %d", got.Raw(), tt.wantRaw)
			}
		})
	}
}

func TestAmount_Comparisons(t *testing.T) {
	t.Parallel()

	a := FromRaw(5)
	b := FromRaw(5)
	c := FromRaw(9)
	z := FromRaw(0)
	n := FromRaw(-3)

	if a.Cmp(b) != 0 {
		t.Fatalf("Cmp equal != 0")
	}
	if a.Cmp(c) != -1 {
		t.Fatalf("Cmp less != -1")
	}
	if c.Cmp(a) != 1 {
		t.Fatalf("Cmp greater != 1")
	}
	if !a.Equal(b) {
		t.Fatalf("Equal failed")
	}
	if a.Equal(c) {
		t.Fatalf("Equal false positive")
	}
	if !z.IsZero() {
		t.Fatalf("IsZero failed on 0")
	}
	if a.IsZero() {
		t.Fatalf("IsZero false positive")
	}
	if !a.IsPositive() {
		t.Fatalf("IsPositive failed")
	}
	if z.IsPositive() {
		t.Fatalf("IsPositive false positive on 0")
	}
	if n.IsPositive() {
		t.Fatalf("IsPositive false positive on -3")
	}
	if !n.IsNegative() {
		t.Fatalf("IsNegative failed")
	}
	if z.IsNegative() {
		t.Fatalf("IsNegative false positive on 0")
	}
	if a.IsNegative() {
		t.Fatalf("IsNegative false positive on 5")
	}
}

func TestAmount_MarshalText(t *testing.T) {
	t.Parallel()

	a := FromRaw(150_000_000) // 1.5
	text, err := a.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText err: %v", err)
	}
	if string(text) != "1.50000000" {
		t.Fatalf("MarshalText = %q", text)
	}
}

func TestAmount_UnmarshalText(t *testing.T) {
	t.Parallel()

	var a Amount
	if err := a.UnmarshalText([]byte("2.50000000")); err != nil {
		t.Fatalf("UnmarshalText err: %v", err)
	}
	if a.Raw() != 250_000_000 {
		t.Fatalf("raw = %d", a.Raw())
	}

	var bad Amount
	if err := bad.UnmarshalText([]byte("not-a-number")); !errors.Is(err, ErrParse) {
		t.Fatalf("want ErrParse, got %v", err)
	}
}

// TestAmount_JSONRoundTrip confirms MarshalText/UnmarshalText work with the
// stdlib encoding/json marshaller as advertised.
func TestAmount_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	type wrapper struct {
		Price Amount `json:"price"`
	}
	in := wrapper{Price: FromRaw(123_456_789)}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal err: %v", err)
	}
	if !strings.Contains(string(data), `"price":"1.23456789"`) {
		t.Fatalf("unexpected JSON: %s", data)
	}

	var out wrapper
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("Unmarshal err: %v", err)
	}
	if !out.Price.Equal(in.Price) {
		t.Fatalf("round-trip mismatch: %d != %d", out.Price.Raw(), in.Price.Raw())
	}
}

func TestAmount_ErrorsTyped(t *testing.T) {
	t.Parallel()
	// Surface test: every sentinel is distinct.
	sentinels := []error{ErrOverflow, ErrParse, ErrNegative, ErrDivisionByZero}
	for i, a := range sentinels {
		for j, b := range sentinels {
			if i != j && errors.Is(a, b) {
				t.Fatalf("sentinel %v conflates with %v", a, b)
			}
		}
	}
}
