package domain

// Distinct named types (not aliases) so the compiler catches ID mix-ups.

type OrderID string
type AccountID string
type TradeID string
type Symbol string
type Asset string

func (o OrderID) IsEmpty() bool   { return o == "" }
func (a AccountID) IsEmpty() bool { return a == "" }
func (t TradeID) IsEmpty() bool   { return t == "" }
func (s Symbol) IsEmpty() bool    { return s == "" }
func (a Asset) IsEmpty() bool     { return a == "" }
