package account

import "errors"

var (
	ErrAccountNotFound       = errors.New("account: account not found")
	ErrAssetNotFound         = errors.New("account: asset not found for account")
	ErrInsufficientAvailable = errors.New("account: insufficient available balance")
	ErrInsufficientReserved  = errors.New("account: insufficient reserved balance")
	ErrInvalidAmount         = errors.New("account: amount must be positive")
	ErrSelfTransfer          = errors.New("account: transfer requires distinct accounts")
)
