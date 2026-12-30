package value

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

// Date is a calendar date with no time of day and no time zone.
// The zero Date is not a valid date.
type Date struct {
	year  int
	month time.Month
	day   int
}

const dateLayout = "2006-01-02"

var ErrDateSyntax = errors.New("not a valid date, use YYYY-MM-DD")

// ParseDate reads a date in YYYY-MM-DD format. It rejects dates that do
// not exist, such as 2027-02-30.
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return Date{}, fmt.Errorf("parse date %q: %w", s, ErrDateSyntax)
	}
	return DateOf(t), nil
}

// Today returns the current date in loc.
func Today(loc *time.Location) Date {
	return DateOf(time.Now().In(loc))
}

// DateOf returns the date of t in the location of t. Use t.In(loc) first
// for the date in another time zone.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{year: y, month: m, day: d}
}

// String returns the date in YYYY-MM-DD format.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.year, int(d.month), d.day)
}

// AddDays returns the date n days later. n can be negative.
func (d Date) AddDays(n int) Date {
	// time.Date normalises a day out of range, such as 32 January.
	return DateOf(time.Date(d.year, d.month, d.day+n, 0, 0, 0, 0, time.UTC))
}

// Weekday returns the day of the week of d.
func (d Date) Weekday() time.Weekday {
	return time.Date(d.year, d.month, d.day, 0, 0, 0, 0, time.UTC).Weekday()
}

// Compare returns -1 if d is before e, 0 if they are equal, and +1 if d
// is after e.
func (d Date) Compare(e Date) int {
	switch {
	case d.year != e.year:
		return cmpInt(d.year, e.year)
	case d.month != e.month:
		return cmpInt(int(d.month), int(e.month))
	default:
		return cmpInt(d.day, e.day)
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// Before reports whether d is before e.
func (d Date) Before(e Date) bool { return d.Compare(e) < 0 }

// After reports whether d is after e.
func (d Date) After(e Date) bool { return d.Compare(e) > 0 }

// Scan reads a Date from a SQLite TEXT column in YYYY-MM-DD format.
func (d *Date) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("value: cannot scan %T into Date", src)
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// Value writes a Date to a SQLite TEXT column in YYYY-MM-DD format.
// The zero Date is an error, so a missing date cannot reach the database.
func (d Date) Value() (driver.Value, error) {
	if d == (Date{}) {
		return nil, errors.New("value: cannot store the zero Date")
	}
	return d.String(), nil
}
