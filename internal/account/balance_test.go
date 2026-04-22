package account

import (
	"math"
	"testing"

	"github.com/cMarianno/clob/internal/money"
)

func amt(t *testing.T, raw int64) money.Amount {
	t.Helper()
	return money.FromRaw(raw)
}

func TestBalance_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		total   int64
		avail   int64
		res     int64
		wantErr bool
	}{
		{"zero_all", 0, 0, 0, false},
		{"happy_pure_available", 100, 100, 0, false},
		{"happy_pure_reserved", 100, 0, 100, false},
		{"happy_split", 100, 60, 40, false},
		{"negative_total", -1, 0, 0, true},
		{"negative_available", 10, -1, 11, true},
		{"negative_reserved", 10, 11, -1, true},
		{"total_mismatch_low", 100, 40, 40, true},
		{"total_mismatch_high", 100, 70, 40, true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := Balance{
				Total:     amt(t, tt.total),
				Available: amt(t, tt.avail),
				Reserved:  amt(t, tt.res),
			}
			err := b.Validate()
			if tt.wantErr && err == nil {
				t.Fatalf("want error, got nil for %+v", b)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v for %+v", err, b)
			}
		})
	}
}

func TestBalance_Validate_ZeroValueIsValid(t *testing.T) {
	t.Parallel()
	var b Balance
	if err := b.Validate(); err != nil {
		t.Fatalf("zero Balance must validate: %v", err)
	}
}

// TestBalance_Validate_OverflowBranch hits the Available+Reserved overflow
// branch. The input is synthetic — Manager's invariants would block it in
// production, but Validate is a defensive last line and must still catch
// it cleanly instead of panicking.
func TestBalance_Validate_OverflowBranch(t *testing.T) {
	t.Parallel()
	b := Balance{
		Total:     money.FromRaw(math.MaxInt64),
		Available: money.FromRaw(math.MaxInt64),
		Reserved:  money.FromRaw(1),
	}
	if err := b.Validate(); err == nil {
		t.Fatalf("want overflow error, got nil")
	}
}
