package value

import (
	"errors"
	"testing"
	"time"
)

func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", s, err)
	}
	return d
}

func TestParseDate(t *testing.T) {
	for _, s := range []string{"2026-03-02", "2028-02-29", "2026-12-31"} {
		d, err := ParseDate(s)
		if err != nil {
			t.Errorf("ParseDate(%q) error: %v", s, err)
			continue
		}
		if got := d.String(); got != s {
			t.Errorf("ParseDate(%q).String() = %q", s, got)
		}
	}
}

func TestParseDateErrors(t *testing.T) {
	for _, s := range []string{
		"2027-02-30",
		"2027-02-29", // 2027 is not a leap year
		"2026-13-01",
		"2026-1-5",
		"05-01-2026",
		"2026/01/05",
		"2026-01-05T00:00:00Z",
		"",
	} {
		if _, err := ParseDate(s); !errors.Is(err, ErrDateSyntax) {
			t.Errorf("ParseDate(%q) error = %v, want ErrDateSyntax", s, err)
		}
	}
}

func TestAddDays(t *testing.T) {
	tests := []struct {
		from string
		n    int
		want string
	}{
		{"2027-01-31", 1, "2027-02-01"}, // month end
		{"2026-12-31", 1, "2027-01-01"}, // year end
		{"2028-02-28", 1, "2028-02-29"}, // leap day
		{"2028-02-28", 2, "2028-03-01"},
		{"2027-02-28", 1, "2027-03-01"}, // no leap day in 2027
		{"2027-01-01", -1, "2026-12-31"},
		{"2026-12-29", -30, "2026-11-29"},
		{"2026-03-01", 365, "2027-03-01"},
		{"2026-03-01", 0, "2026-03-01"},
	}
	for _, tt := range tests {
		if got := mustDate(t, tt.from).AddDays(tt.n).String(); got != tt.want {
			t.Errorf("%s.AddDays(%d) = %s, want %s", tt.from, tt.n, got, tt.want)
		}
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"2026-03-02", "2026-03-02", 0},
		{"2026-03-02", "2026-03-03", -1},
		{"2026-03-31", "2026-04-01", -1},
		{"2026-12-31", "2027-01-01", -1},
		{"2027-01-01", "2026-12-31", 1},
	}
	for _, tt := range tests {
		a, b := mustDate(t, tt.a), mustDate(t, tt.b)
		if got := a.Compare(b); got != tt.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := a.Before(b); got != (tt.want < 0) {
			t.Errorf("%s.Before(%s) = %v", tt.a, tt.b, got)
		}
		if got := a.After(b); got != (tt.want > 0) {
			t.Errorf("%s.After(%s) = %v", tt.a, tt.b, got)
		}
	}
}

func TestDateIsComparable(t *testing.T) {
	// Date is a map key and is compared with == in the domain.
	if mustDate(t, "2026-03-02") != mustDate(t, "2026-03-02") {
		t.Error("equal dates are not ==")
	}
}

func TestToday(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().In(berlin)
	got := Today(berlin)
	after := time.Now().In(berlin)

	// Two reads of the clock guard against a test that runs at midnight.
	if got.String() != before.Format(dateLayout) && got.String() != after.Format(dateLayout) {
		t.Errorf("Today = %s, want %s", got, before.Format(dateLayout))
	}
}

func TestDateSQLRoundTrip(t *testing.T) {
	d := mustDate(t, "2026-03-02")
	v, err := d.Value()
	if err != nil {
		t.Fatalf("Value() error: %v", err)
	}
	if v != "2026-03-02" {
		t.Errorf("Value() = %#v, want \"2026-03-02\"", v)
	}

	var got Date
	if err := got.Scan(v); err != nil {
		t.Fatalf("Scan(%v) error: %v", v, err)
	}
	if got != d {
		t.Errorf("round trip gave %s, want %s", got, d)
	}

	var fromBytes Date
	if err := fromBytes.Scan([]byte("2026-03-02")); err != nil || fromBytes != d {
		t.Errorf("Scan([]byte) = %s, %v", fromBytes, err)
	}
}

func TestDateScanErrors(t *testing.T) {
	var d Date
	for _, src := range []any{nil, int64(20260302), "2027-02-30", "not a date"} {
		if err := d.Scan(src); err == nil {
			t.Errorf("Scan(%#v) did not return an error", src)
		}
	}
}

func TestZeroDateValueIsError(t *testing.T) {
	if _, err := (Date{}).Value(); err == nil {
		t.Error("Value() of the zero Date did not return an error")
	}
}

func TestDateOf(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// 23:30 UTC on 31 December is already 1 January in Berlin.
	utc := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	if got := DateOf(utc).String(); got != "2026-12-31" {
		t.Errorf("DateOf(UTC) = %s, want 2026-12-31", got)
	}
	if got := DateOf(utc.In(berlin)).String(); got != "2027-01-01" {
		t.Errorf("DateOf(Berlin) = %s, want 2027-01-01", got)
	}
}

func TestWeekday(t *testing.T) {
	for in, want := range map[string]time.Weekday{
		"2026-12-28": time.Monday,
		"2026-12-30": time.Wednesday,
		"2027-01-02": time.Saturday,
		"2027-01-03": time.Sunday,
		"2028-02-29": time.Tuesday,
	} {
		if got := mustDate(t, in).Weekday(); got != want {
			t.Errorf("%s.Weekday() = %s, want %s", in, got, want)
		}
	}
}
