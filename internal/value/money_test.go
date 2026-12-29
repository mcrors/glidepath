package value

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func TestParseMoney(t *testing.T) {
	tests := []struct {
		in   string
		want Money
	}{
		{"98.4567", 984567},
		{"98,4567", 984567},
		{"1000", 10000000},
		{"1.5", 15000},
		{"0,01", 100},
		{"0", 0},
		{"-0", 0},
		{"-1.5", -15000},
		{"922337203685477.5807", math.MaxInt64},
		{"-922337203685477.5808", math.MinInt64},
	}
	for _, tt := range tests {
		got, err := ParseMoney(tt.in)
		if err != nil {
			t.Errorf("ParseMoney(%q) error: %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseMoney(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseMoneyErrors(t *testing.T) {
	tests := []struct {
		in   string
		want error
	}{
		{"1.000,50", ErrMoneySyntax},
		{"1,000.50", ErrMoneySyntax},
		{"98.45678", ErrMoneyPlaces},
		{"abc", ErrMoneySyntax},
		{"", ErrMoneySyntax},
		{"-", ErrMoneySyntax},
		{"1.", ErrMoneySyntax},
		{".5", ErrMoneySyntax},
		{"+1", ErrMoneySyntax},
		{"--1", ErrMoneySyntax},
		{"1 000", ErrMoneySyntax},
		{" 1", ErrMoneySyntax},
		{"€1", ErrMoneySyntax},
		{"922337203685477.5808", ErrMoneyRange},
		{"-922337203685477.5809", ErrMoneyRange},
		{"99999999999999999999", ErrMoneyRange},
	}
	for _, tt := range tests {
		got, err := ParseMoney(tt.in)
		if !errors.Is(err, tt.want) {
			t.Errorf("ParseMoney(%q) = %d, %v; want error %v", tt.in, got, err, tt.want)
		}
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		m      Money
		places int
		want   string
	}{
		{984567, 4, "98.4567"},
		{984567, 2, "98.46"},
		{984567, 0, "98"},
		{15000, 2, "1.50"},
		{10000000, 2, "1000.00"},
		{0, 2, "0.00"},
		// Half rounds away from zero.
		{150, 2, "0.02"},
		{-150, 2, "-0.02"},
		{149, 2, "0.01"},
		{-149, 2, "-0.01"},
		{5000, 0, "1"},
		{-5000, 0, "-1"},
		{4999, 0, "0"},
		// A negative value that rounds to zero has no minus sign.
		{-49, 2, "0.00"},
		{math.MaxInt64, 4, "922337203685477.5807"},
		{math.MinInt64, 4, "-922337203685477.5808"},
		{math.MinInt64, 2, "-922337203685477.58"},
	}
	for _, tt := range tests {
		if got := tt.m.Format(tt.places); got != tt.want {
			t.Errorf("Money(%d).Format(%d) = %q, want %q", tt.m, tt.places, got, tt.want)
		}
	}
}

func TestFormatPanicsOnBadPlaces(t *testing.T) {
	for _, places := range []int{-1, 5} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Format(%d) did not panic", places)
				}
			}()
			Money(1).Format(places)
		}()
	}
}

func TestTimes(t *testing.T) {
	if got, want := Money(984567).Times(3), Money(2953701); got != want {
		t.Errorf("Times = %d, want %d", got, want)
	}
}

func TestMulDiv(t *testing.T) {
	tests := []struct {
		name     string
		m        Money
		num, den int64
		want     Money
	}{
		// The PRD spread example: €1,000 split by gaps of €150 and €1,250
		// out of €1,400.
		{"PRD small cap share", 10000000, 150, 1400, 1071428},
		{"PRD bonds share", 10000000, 1250, 1400, 8928571},
		{"exact", 300, 2, 3, 200},
		{"rounds down", 10, 1, 3, 3},
		{"negative rounds toward negative infinity", -10, 1, 3, -4},
		{"negative denominator", 10, 1, -3, -4},
		{"two negatives", -10, -1, 3, 3},
		{"zero", 0, 5, 7, 0},
	}
	for _, tt := range tests {
		if got := MulDiv(tt.m, tt.num, tt.den); got != tt.want {
			t.Errorf("%s: MulDiv(%d, %d, %d) = %d, want %d",
				tt.name, tt.m, tt.num, tt.den, got, tt.want)
		}
	}
}

func TestMulDivNearLimit(t *testing.T) {
	// m × num is far above the int64 limit, but the result fits.
	tests := []struct {
		m        Money
		num, den int64
	}{
		{math.MaxInt64, 3, 4},
		{math.MaxInt64, math.MaxInt64, math.MaxInt64},
		{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64},
		{math.MinInt64, 1, 1},
	}
	for _, tt := range tests {
		want := new(big.Int).Mul(big.NewInt(int64(tt.m)), big.NewInt(tt.num))
		// big.Int.Div rounds toward negative infinity for a positive divisor.
		want.Div(want, big.NewInt(tt.den))

		got := MulDiv(tt.m, tt.num, tt.den)
		if !want.IsInt64() || Money(want.Int64()) != got {
			t.Errorf("MulDiv(%d, %d, %d) = %d, want %s", tt.m, tt.num, tt.den, got, want)
		}
	}
}

func TestMulDivPanics(t *testing.T) {
	tests := []struct {
		name     string
		m        Money
		num, den int64
	}{
		{"zero denominator", 1, 1, 0},
		{"result too large", math.MaxInt64, 2, 1},
		{"negative result too large", math.MinInt64, -1, 1},
	}
	for _, tt := range tests {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: MulDiv did not panic", tt.name)
				}
			}()
			MulDiv(tt.m, tt.num, tt.den)
		}()
	}
}

func TestMoneySQLRoundTrip(t *testing.T) {
	for _, m := range []Money{0, 984567, -15000, math.MaxInt64, math.MinInt64} {
		v, err := m.Value()
		if err != nil {
			t.Fatalf("Money(%d).Value() error: %v", m, err)
		}
		var got Money
		if err := got.Scan(v); err != nil {
			t.Fatalf("Scan(%v) error: %v", v, err)
		}
		if got != m {
			t.Errorf("round trip of %d gave %d", m, got)
		}
	}
}

func TestMoneyScanRejectsOtherTypes(t *testing.T) {
	var m Money
	for _, src := range []any{nil, "1.5", 1.5, []byte("15000")} {
		if err := m.Scan(src); err == nil {
			t.Errorf("Scan(%#v) did not return an error", src)
		}
	}
}

func FuzzFormatParse(f *testing.F) {
	for _, v := range []int64{0, 1, -1, 984567, -15000, math.MaxInt64, math.MinInt64} {
		f.Add(v)
	}
	f.Fuzz(func(t *testing.T, v int64) {
		s := Money(v).Format(4)
		got, err := ParseMoney(s)
		if err != nil {
			t.Fatalf("ParseMoney(%q) error: %v", s, err)
		}
		if got != Money(v) {
			t.Fatalf("Format(4) then ParseMoney: %d -> %q -> %d", v, s, got)
		}
	})
}
