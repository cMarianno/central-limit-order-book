// Package money: fixed-point Amount.
package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const Scale = 8 // satoshi convention; price*qty can overflow, see Notional.

const scaleFactor int64 = 1_0000_0000 // 10^8

// Amount is a signed int64 scaled by 10^Scale. Negatives are allowed so
// Sub/Neg stay closed; balance-like callers must reject negatives themselves.
type Amount struct {
	raw int64
}

func FromRaw(raw int64) Amount { return Amount{raw: raw} }


func FromUnits(units int64) (Amount, error) {
	const maxUnits = math.MaxInt64 / scaleFactor
	const minUnits = math.MinInt64 / scaleFactor
	if units > maxUnits || units < minUnits {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: units * scaleFactor}, nil
}

func (a Amount) Raw() int64 { return a.raw }

// Parse reads a plain decimal ("1234.56", "-0.00000001"); rejects exponents
// and any fractional digits beyond Scale.
func Parse(s string) (Amount, error) {
	if s == "" {
		return Amount{}, fmt.Errorf("%w: empty string", ErrParse)
	}

	neg := false
	i := 0
	switch s[0] {
	case '+':
		i = 1
	case '-':
		neg = true
		i = 1
	}
	if i == len(s) {
		return Amount{}, fmt.Errorf("%w: no digits after sign", ErrParse)
	}

	intPart := s[i:]
	fracPart := ""
	if dot := strings.IndexByte(intPart, '.'); dot >= 0 {
		fracPart = intPart[dot+1:]
		intPart = intPart[:dot]
	}

	if intPart == "" {
		return Amount{}, fmt.Errorf("%w: missing integer part", ErrParse)
	}
	if !allDigits(intPart) {
		return Amount{}, fmt.Errorf("%w: non-digit in integer part", ErrParse)
	}
	if strings.ContainsRune(s, '.') && fracPart == "" {
		return Amount{}, fmt.Errorf("%w: missing fractional digits after dot", ErrParse)
	}
	if !allDigits(fracPart) {
		return Amount{}, fmt.Errorf("%w: non-digit in fractional part", ErrParse)
	}
	if len(fracPart) > Scale {
		return Amount{}, fmt.Errorf("%w: more than %d fractional digits", ErrParse, Scale)
	}

	fracPadded := fracPart + strings.Repeat("0", Scale-len(fracPart))
	joined := intPart + fracPadded
	if neg {
		joined = "-" + joined
	}
	raw, err := strconv.ParseInt(joined, 10, 64)
	if err != nil {
		return Amount{}, fmt.Errorf("%w: %v", ErrOverflow, err)
	}
	return Amount{raw: raw}, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (a Amount) String() string {
	raw := a.raw
	neg := raw < 0

	// math.MinInt64: -raw would overflow.
	var abs uint64
	if neg {
		abs = uint64(-(raw + 1)) + 1
	} else {
		abs = uint64(raw)
	}

	intPart := abs / uint64(scaleFactor)
	fracPart := abs % uint64(scaleFactor)

	var b strings.Builder
	b.Grow(24)
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatUint(intPart, 10))
	b.WriteByte('.')
	frac := strconv.FormatUint(fracPart, 10)
	for i := 0; i < Scale-len(frac); i++ {
		b.WriteByte('0')
	}
	b.WriteString(frac)
	return b.String()
}

func (a Amount) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

func (a *Amount) UnmarshalText(data []byte) error {
	parsed, err := Parse(string(data))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

func (a Amount) Add(b Amount) (Amount, error) {
	sum := a.raw + b.raw
	if (a.raw >= 0 && b.raw >= 0 && sum < 0) || (a.raw < 0 && b.raw < 0 && sum >= 0) {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: sum}, nil
}

func (a Amount) Sub(b Amount) (Amount, error) {
	diff := a.raw - b.raw
	if (b.raw > 0 && a.raw < 0 && diff >= 0) || (b.raw < 0 && a.raw > 0 && diff < 0) {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: diff}, nil
}

func (a Amount) Neg() (Amount, error) {
	if a.raw == math.MinInt64 {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: -a.raw}, nil
}

// MulInt64 multiplies by a plain scalar; do not use for price*qty (see Notional).
func (a Amount) MulInt64(k int64) (Amount, error) {
	if a.raw == 0 || k == 0 {
		return Amount{}, nil
	}
	if a.raw == math.MinInt64 || k == math.MinInt64 {
		return Amount{}, ErrOverflow
	}
	product := a.raw * k
	if product/k != a.raw {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: product}, nil
}

func (a Amount) Cmp(b Amount) int {
	switch {
	case a.raw < b.raw:
		return -1
	case a.raw > b.raw:
		return 1
	default:
		return 0
	}
}

func (a Amount) Equal(b Amount) bool  { return a.raw == b.raw }
func (a Amount) IsZero() bool         { return a.raw == 0 }
func (a Amount) IsPositive() bool     { return a.raw > 0 }
func (a Amount) IsNegative() bool     { return a.raw < 0 }
