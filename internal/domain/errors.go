package domain

import "errors"

// The store and the price source return these errors, and the web layer
// checks them. They are here, so web can check them without an import of
// store or prices.
var (
	// ErrNotFound means that no row has the given ID.
	ErrNotFound = errors.New("not found")
	// ErrInUse means that other rows still refer to the row, so the
	// delete or change is not possible.
	ErrInUse = errors.New("in use")
	// ErrDuplicate means that a row with the same unique values exists.
	ErrDuplicate = errors.New("duplicate")
	// ErrUnknownSymbol means that the price source does not know the
	// ticker on the exchange.
	ErrUnknownSymbol = errors.New("unknown symbol")
)
