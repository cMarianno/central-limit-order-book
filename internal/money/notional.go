package money

import "math/big"

var bigScaleFactor = new(big.Int).SetInt64(scaleFactor)

// Notional returns price*qty at Scale, going through big.Int to avoid the
// 10^(2*Scale) int64 overflow; truncates toward zero.
func Notional(price, qty Amount) (Amount, error) {
	if price.raw == 0 || qty.raw == 0 {
		return Amount{}, nil
	}

	var product, result big.Int
	product.Mul(big.NewInt(price.raw), big.NewInt(qty.raw))
	result.Quo(&product, bigScaleFactor)

	if !result.IsInt64() {
		return Amount{}, ErrOverflow
	}
	return Amount{raw: result.Int64()}, nil
}
