package web

import (
	"testing"

	"github.com/mcrors/glidepath/internal/value"
)

func TestGroupThousands(t *testing.T) {
	for in, want := range map[string]string{
		"0.00":                 "0.00",
		"999.99":               "999.99",
		"1000.00":              "1,000.00",
		"1700.00":              "1,700.00",
		"123456.7":             "123,456.7",
		"1234567.89":           "1,234,567.89",
		"-1234.50":             "-1,234.50",
		"-999.00":              "-999.00",
		"1234":                 "1,234",
		"922337203685477.5807": "922,337,203,685,477.5807",
	} {
		if got := groupThousands(in); got != want {
			t.Errorf("groupThousands(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatAmountAndPrice(t *testing.T) {
	if got := formatAmount(value.Money(17000000)); got != "€1,700.00" {
		t.Errorf("formatAmount = %q, want €1,700.00", got)
	}
	if got := formatPrice(value.Money(12345678)); got != "€1,234.5678" {
		t.Errorf("formatPrice = %q, want €1,234.5678", got)
	}
}
