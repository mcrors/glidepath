package web

import (
	"strings"

	"github.com/mcrors/glidepath/internal/value"
)

// formatAmount shows an amount with 2 decimals and thousands separators:
// "€1,700.00".
func formatAmount(m value.Money) string {
	return "€" + groupThousands(m.Format(2))
}

// formatPrice shows a price per unit with 4 decimals, as DEGIRO and EODHD
// can have more than 2: "€1,234.5678".
func formatPrice(m value.Money) string {
	return "€" + groupThousands(m.Format(4))
}

// groupThousands puts a comma between each group of 3 digits of the whole
// part of a number, such as "-1234567.89" to "-1,234,567.89". Use it for
// display only: ParseMoney does not accept the commas.
func groupThousands(s string) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")

	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	if hasFrac {
		b.WriteString("." + frac)
	}
	return sign + b.String()
}
