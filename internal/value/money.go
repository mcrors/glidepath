// Package value holds the base value types of Glidepath: Money and Date.
package value

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// Money is an amount in euros, in units of 1/10,000 EUR.
// €98.4567 is Money(984567).
type Money int64

// maxPlaces is the number of decimal places that Money holds.
const maxPlaces = 4

var pow10 = [maxPlaces + 1]uint64{1, 10, 100, 1000, 10000}

var (
	ErrMoneySyntax = errors.New("not a valid amount")
	ErrMoneyPlaces = errors.New("more than 4 decimals")
	ErrMoneyRange  = errors.New("amount out of range")
)

// ParseMoney reads an amount such as "98.4567" or "98,4567".
// A comma or a point is the decimal mark. Thousands separators are not
// accepted, so "1.000,50" and "1,000.50" are errors. A leading minus is
// accepted. The input must not have spaces.
func ParseMoney(s string) (Money, error) {
	digits, neg, err := moneyDigits(s)
	if err != nil {
		return 0, fmt.Errorf("parse money %q: %w", s, err)
	}

	limit := uint64(math.MaxInt64)
	if neg {
		limit++ // the magnitude of math.MinInt64
	}
	var u uint64
	for _, c := range digits {
		d := uint64(c - '0')
		if u > (limit-d)/10 {
			return 0, fmt.Errorf("parse money %q: %w", s, ErrMoneyRange)
		}
		u = u*10 + d
	}

	if neg {
		// For u == 1<<63 this wraps to math.MinInt64, which is correct.
		return Money(-int64(u)), nil
	}
	return Money(u), nil
}

// moneyDigits checks the syntax of s. It returns the digits of the amount
// in units of 1/10,000, with the decimal mark removed and the fraction
// padded to 4 places, and whether the amount is negative.
func moneyDigits(s string) (digits string, neg bool, err error) {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		neg, s = true, rest
	}

	whole, frac, hasMark := s, "", false
	if i := strings.IndexAny(s, ".,"); i >= 0 {
		whole, frac, hasMark = s[:i], s[i+1:], true
	}

	if !isDigits(whole) || (hasMark && !isDigits(frac)) {
		return "", false, ErrMoneySyntax
	}
	if len(frac) > maxPlaces {
		return "", false, ErrMoneyPlaces
	}
	return whole + frac + strings.Repeat("0", maxPlaces-len(frac)), neg, nil
}

// isDigits reports whether s is not empty and holds ASCII digits only.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Format returns the amount with the given number of decimals, 0 to 4.
// It rounds half away from zero. The decimal mark is a point, and the
// output has no currency symbol and no thousands separators.
func (m Money) Format(places int) string {
	if places < 0 || places > maxPlaces {
		panic(fmt.Sprintf("value: Money.Format places %d out of range 0-4", places))
	}

	u, neg := abs(int64(m))
	div := pow10[maxPlaces-places]
	q := u/div + (u%div)*2/div // add 1 if the remainder is half or more
	unit := pow10[places]

	var b strings.Builder
	if neg && q != 0 {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatUint(q/unit, 10))
	if places > 0 {
		fmt.Fprintf(&b, ".%0*d", places, q%unit)
	}
	return b.String()
}

// Times returns the cost of units at price m.
func (m Money) Times(units int64) Money {
	return m * Money(units)
}

// MulDiv returns m × num ÷ den, rounded down (toward negative infinity).
// The product uses 128 bits, so it cannot overflow. MulDiv panics if den
// is 0 or if the result does not fit in Money.
func MulDiv(m Money, num, den int64) Money {
	if den == 0 {
		panic("value: MulDiv by zero")
	}
	um, negM := abs(int64(m))
	un, negN := abs(num)
	ud, negD := abs(den)
	neg := negM != negN != negD

	hi, lo := bits.Mul64(um, un)
	if hi >= ud {
		panic("value: MulDiv overflow")
	}
	q, r := bits.Div64(hi, lo, ud)
	if neg && r != 0 {
		q++
	}

	limit := uint64(math.MaxInt64)
	if neg {
		limit++
	}
	if q > limit {
		panic("value: MulDiv overflow")
	}
	if neg {
		return Money(-int64(q))
	}
	return Money(q)
}

// abs returns the magnitude of x and whether x is negative.
// It is correct for math.MinInt64.
func abs(x int64) (uint64, bool) {
	if x < 0 {
		return uint64(-(x + 1)) + 1, true
	}
	return uint64(x), false
}

// Scan reads Money from a SQLite INTEGER column.
func (m *Money) Scan(src any) error {
	v, ok := src.(int64)
	if !ok {
		return fmt.Errorf("value: cannot scan %T into Money", src)
	}
	*m = Money(v)
	return nil
}

// Value writes Money to a SQLite INTEGER column.
func (m Money) Value() (driver.Value, error) {
	return int64(m), nil
}
