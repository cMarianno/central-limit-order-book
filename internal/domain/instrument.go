package domain

import "fmt"

type Instrument struct {
	Symbol Symbol
	Base   Asset
	Quote  Asset
}

func NewInstrument(symbol Symbol, base, quote Asset) (Instrument, error) {
	if symbol.IsEmpty() {
		return Instrument{}, fmt.Errorf("%w: empty symbol", ErrInvalidInstrument)
	}
	if base.IsEmpty() {
		return Instrument{}, fmt.Errorf("%w: empty base asset", ErrInvalidInstrument)
	}
	if quote.IsEmpty() {
		return Instrument{}, fmt.Errorf("%w: empty quote asset", ErrInvalidInstrument)
	}
	if base == quote {
		return Instrument{}, fmt.Errorf("%w: base equals quote (%q)", ErrInvalidInstrument, base)
	}
	return Instrument{Symbol: symbol, Base: base, Quote: quote}, nil
}
