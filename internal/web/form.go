package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mcrors/glidepath/internal/value"
)

// form reads the fields of a submitted form and collects one message for
// each field that is wrong. The helpers check the format only. Each
// handler adds its own rules, such as "greater than 0".
type form struct {
	values url.Values
	Errors map[string]string // field name → message
}

// parseForm reads the body of a POST or PUT request.
func parseForm(r *http.Request) (*form, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return &form{values: r.PostForm, Errors: make(map[string]string)}, nil
}

// queryForm reads the query string of a GET request, such as the amount
// of the spread.
func queryForm(r *http.Request) *form {
	return &form{values: r.URL.Query(), Errors: make(map[string]string)}
}

// Get returns the trimmed text of a field, so a form with errors can show
// the values that the owner typed.
func (f *form) Get(name string) string {
	return strings.TrimSpace(f.values.Get(name))
}

// Fail records a message for a field. The first message of a field wins.
func (f *form) Fail(name, message string) {
	if _, ok := f.Errors[name]; !ok {
		f.Errors[name] = message
	}
}

// Valid reports whether no field has a message.
func (f *form) Valid() bool {
	return len(f.Errors) == 0
}

// text returns a field that must not be empty.
func (f *form) text(name, message string) string {
	v := f.Get(name)
	if v == "" {
		f.Fail(name, message)
	}
	return v
}

// money returns an amount, such as "98.45" or "98,45".
func (f *form) money(name string) value.Money {
	m, err := value.ParseMoney(f.Get(name))
	switch {
	case err == nil:
		return m
	case errors.Is(err, value.ErrMoneyPlaces):
		f.Fail(name, "Use a maximum of 4 decimals.")
	case errors.Is(err, value.ErrMoneyRange):
		f.Fail(name, "The amount is too large.")
	default:
		f.Fail(name, "Enter an amount such as 98.45.")
	}
	return 0
}

// date returns a date in YYYY-MM-DD format.
func (f *form) date(name string) value.Date {
	d, err := value.ParseDate(f.Get(name))
	if err != nil {
		f.Fail(name, "Enter a date as YYYY-MM-DD.")
	}
	return d
}

// wholeNumber returns a whole number, such as "10" or "-3". The handler
// checks the range.
func (f *form) wholeNumber(name string) int64 {
	v := f.Get(name)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || strings.HasPrefix(v, "+") {
		f.Fail(name, "Enter a whole number.")
		return 0
	}
	return n
}

// percent returns a percentage from 0 to 100 with a maximum of 2
// decimals, in basis points: "60" gives 6000 and "12,5" gives 1250.
func (f *form) percent(name string) int64 {
	// Money has 4 decimals, so a percentage read as Money is basis
	// points × 100.
	m, err := value.ParseMoney(f.Get(name))
	switch {
	case err != nil && errors.Is(err, value.ErrMoneyPlaces), err == nil && m%100 != 0:
		f.Fail(name, "Use a maximum of 2 decimals.")
		return 0
	case err != nil || m < 0 || m > 100*10000:
		f.Fail(name, "Enter a percentage from 0 to 100.")
		return 0
	}
	return int64(m) / 100
}

// id returns the ID of an item that the owner selected in a list.
func (f *form) id(name, message string) int64 {
	n, err := strconv.ParseInt(f.Get(name), 10, 64)
	if err != nil || n <= 0 {
		f.Fail(name, message)
		return 0
	}
	return n
}
