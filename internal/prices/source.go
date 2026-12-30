// Package prices gets daily closing prices from an external source and
// stores them.
package prices

import (
	"context"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

// Symbol names an ETF listing at a price source.
type Symbol struct {
	Ticker   string // "VWCE"
	Exchange string // "XETRA"
}

// String returns the symbol in EODHD format, such as "VWCE.XETRA".
func (s Symbol) String() string {
	return s.Ticker + "." + s.Exchange
}

// Source gets daily closing prices. A change of provider replaces the
// Source only.
type Source interface {
	// ClosingPrices returns the closing prices of s from from to to,
	// both included, sorted by date.
	ClosingPrices(ctx context.Context, s Symbol, from, to value.Date) ([]domain.Price, error)
}
