// Package domain holds the Glidepath data types and the spread and
// performance calculations. It has no SQL, HTTP or clock code.
package domain

import "github.com/mcrors/glidepath/internal/value"

// Category is a bucket of the portfolio with a target share.
type Category struct {
	ID       int64
	Name     string
	TargetBP int64 // basis points, 6000 = 60%
}

// ETF is one fund. It belongs to exactly one category.
type ETF struct {
	ID         int64
	Ticker     string // "VWCE"
	Name       string
	Exchange   string // EODHD exchange code, "XETRA"
	CategoryID int64
	IsDefault  bool // the ETF in its category that gets new money
}

// Purchase is one buy, copied from the DEGIRO confirmation.
type Purchase struct {
	ID    int64
	ETFID int64
	Date  value.Date
	Units int64
	Price value.Money // price per unit
	Fee   value.Money
}

// Price is the closing price of an ETF on one date. It has no ETF field:
// the map key or the argument that holds it says which ETF it belongs to.
type Price struct {
	Date  value.Date
	Close value.Money
}
