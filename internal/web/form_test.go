package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mcrors/glidepath/internal/value"
)

// newForm returns a form with one field "f" set to v.
func newForm(t *testing.T, v string) *form {
	t.Helper()
	body := url.Values{"f": {v}}.Encode()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	f, err := parseForm(r)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// check runs read on a form with field "f" set to in. It fails the test
// if the message is not wantMsg ("" means valid) or the value is not want.
func check[T comparable](t *testing.T, in string, read func(*form) T, want T, wantMsg string) {
	t.Helper()
	f := newForm(t, in)
	got := read(f)
	if msg := f.Errors["f"]; msg != wantMsg {
		t.Errorf("%q: message %q, want %q", in, msg, wantMsg)
	}
	if wantMsg == "" && got != want {
		t.Errorf("%q: value %v, want %v", in, got, want)
	}
	if f.Valid() != (wantMsg == "") {
		t.Errorf("%q: Valid() = %v", in, f.Valid())
	}
}

func TestFormText(t *testing.T) {
	read := func(f *form) string { return f.text("f", "Enter a name.") }
	check(t, "  Bonds ", read, "Bonds", "")
	check(t, "", read, "", "Enter a name.")
	check(t, "   ", read, "", "Enter a name.")
}

func TestFormMoney(t *testing.T) {
	read := func(f *form) value.Money { return f.money("f") }
	check(t, "98.45", read, 984500, "")
	check(t, "98,4567", read, 984567, "")
	check(t, " 1.5 ", read, 15000, "")
	check(t, "98.45678", read, 0, "Use a maximum of 4 decimals.")
	check(t, "abc", read, 0, "Enter an amount such as 98.45.")
	check(t, "", read, 0, "Enter an amount such as 98.45.")
	check(t, "1.000,50", read, 0, "Enter an amount such as 98.45.")
	check(t, "99999999999999999", read, 0, "The amount is too large.")
}

func TestFormDate(t *testing.T) {
	read := func(f *form) string { return f.date("f").String() }
	check(t, "2026-03-02", read, "2026-03-02", "")
	check(t, "2026-02-30", read, "", "Enter a date as YYYY-MM-DD.")
	check(t, "02/03/2026", read, "", "Enter a date as YYYY-MM-DD.")
	check(t, "", read, "", "Enter a date as YYYY-MM-DD.")
}

func TestFormWholeNumber(t *testing.T) {
	read := func(f *form) int64 { return f.wholeNumber("f") }
	check(t, "10", read, 10, "")
	check(t, "-3", read, -3, "")
	check(t, "0", read, 0, "")
	check(t, "1.5", read, 0, "Enter a whole number.")
	check(t, "+3", read, 0, "Enter a whole number.")
	check(t, "ten", read, 0, "Enter a whole number.")
	check(t, "", read, 0, "Enter a whole number.")
}

func TestFormPercent(t *testing.T) {
	read := func(f *form) int64 { return f.percent("f") }
	check(t, "60", read, 6000, "")
	check(t, "60.0", read, 6000, "")
	check(t, "60,00", read, 6000, "")
	check(t, "12.5", read, 1250, "")
	check(t, "0", read, 0, "")
	check(t, "100", read, 10000, "")
	check(t, "100.01", read, 0, "Enter a percentage from 0 to 100.")
	check(t, "-1", read, 0, "Enter a percentage from 0 to 100.")
	check(t, "12.345", read, 0, "Use a maximum of 2 decimals.")
	check(t, "12.34567", read, 0, "Use a maximum of 2 decimals.")
	check(t, "sixty", read, 0, "Enter a percentage from 0 to 100.")
}

func TestFormID(t *testing.T) {
	read := func(f *form) int64 { return f.id("f", "Select a category.") }
	check(t, "3", read, 3, "")
	check(t, "0", read, 0, "Select a category.")
	check(t, "-1", read, 0, "Select a category.")
	check(t, "", read, 0, "Select a category.")
}

func TestFormFirstMessageWins(t *testing.T) {
	f := newForm(t, "")
	f.Fail("f", "first")
	f.Fail("f", "second")
	if f.Errors["f"] != "first" {
		t.Errorf("message = %q, want first", f.Errors["f"])
	}
}
