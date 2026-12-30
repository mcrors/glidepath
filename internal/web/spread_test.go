package web

import (
	"net/http"
	"strings"
	"testing"
)

// seedPRDExample is the PRD example of GP-18 in the database: targets
// 60/15/25, current values €7,000, €1,500 and €1,500, unit prices €100,
// €30 and €50.
var seedPRDExample = []string{
	"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Whole market', 6000)",
	"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Small cap', 1500)",
	"INSERT INTO categories (id, name, target_bp) VALUES (3, 'Bonds', 2500)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'IUSN', 'World Small Cap', 'XETRA', 2, 1)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (3, 'AGGH', 'Global Agg', 'XETRA', 3, 1)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-03-02', 70, 1000000, 0)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (2, '2026-03-02', 50, 300000, 0)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (3, '2026-03-02', 30, 500000, 0)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-12-29', 1000000)",
	"INSERT INTO prices (etf_id, date, close) VALUES (2, '2026-12-29', 300000)",
	"INSERT INTO prices (etf_id, date, close) VALUES (3, '2026-12-29', 500000)",
}

// lineOf returns the HTML of the result row of one ticker.
func lineOf(t *testing.T, body, ticker string) string {
	t.Helper()
	i := strings.Index(body, ">"+ticker+"<")
	if i < 0 {
		t.Fatalf("no line for %s in:\n%s", ticker, body)
	}
	start := strings.LastIndex(body[:i], "<tr")
	end := strings.Index(body[i:], "</tr>")
	return body[start : i+end]
}

func TestSpreadPRDExample(t *testing.T) {
	h := dashboardServer(t, nil, seedPRDExample...)
	body := wantStatus(t, htmxGet(h, "/spread/result?amount=1000"), http.StatusOK)

	assertContains(t, lineOf(t, body, "IUSN"), "Small cap", "€30.0000", "2026-12-29", ">3<", "€90.00")
	assertContains(t, lineOf(t, body, "AGGH"), "Bonds", "€50.0000", ">18<", "€900.00")
	assertContains(t, lineOf(t, body, "VWCE"), "Whole market", ">0<", "€0.00")
	assertContains(t, body, "To invest", "€990.00", "Leftover", "€10.00")

	// An htmx request gets only the result block.
	assertNotContains(t, body, "<html", "How much do you want to invest?")
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="spread-result">`) {
		t.Errorf("response is not the result block:\n%s", body)
	}
}

func TestSpreadAmountWithComma(t *testing.T) {
	h := dashboardServer(t, nil, seedPRDExample...)
	body := wantStatus(t, htmxGet(h, "/spread/result?amount=1000,00"), http.StatusOK)
	assertContains(t, body, "€10.00")
}

func TestSpreadPageWithAmount(t *testing.T) {
	h := dashboardServer(t, nil, seedPRDExample...)
	body := wantStatus(t, get(h, "/spread?amount=1000"), http.StatusOK)
	assertContains(t, body, "<html", `name="amount" value="1000"`, ">18<", "€10.00",
		"Fees are not included. Leave room for DEGIRO order fees.",
		`hx-get="/spread/result"`, `hx-trigger="input changed delay:300ms"`,
		`href="/spread"`)
}

func TestSpreadEmptyAndBadAmounts(t *testing.T) {
	h := dashboardServer(t, nil, seedPRDExample...)
	tests := []struct {
		query, want string
	}{
		{"", "Enter an amount to see the spread."},
		{"?amount=", "Enter an amount to see the spread."},
		{"?amount=abc", "Enter an amount such as 98.45."},
		{"?amount=1.23456", "Use a maximum of 4 decimals."},
		{"?amount=0", "Enter an amount greater than 0."},
		{"?amount=-5", "Enter an amount greater than 0."},
	}
	for _, tt := range tests {
		// Always 200: the spread is a calculation, not a saved form.
		body := wantStatus(t, htmxGet(h, "/spread/result"+tt.query), http.StatusOK)
		assertContains(t, body, tt.want)
	}
}

func TestSpreadWarning(t *testing.T) {
	h := dashboardServer(t, nil, seedPRDExample...)
	body := wantStatus(t, htmxGet(h, "/spread/result?amount=20"), http.StatusOK)
	assertContains(t, body, "The amount buys no units.", "Leftover", "€20.00")
}

func TestSpreadProblemTexts(t *testing.T) {
	seed := append(append([]string(nil), seedPRDExample...),
		"UPDATE categories SET target_bp = 2000 WHERE id = 3", // 95%
		"UPDATE etfs SET is_default = 0 WHERE id = 2",         // small cap: no default
		"DELETE FROM prices WHERE etf_id = 3",                 // bonds: no price
	)
	h := dashboardServer(t, nil, seed...)
	body := wantStatus(t, htmxGet(h, "/spread/result?amount=1000"), http.StatusOK)
	assertContains(t, body,
		"The spread cannot run yet.",
		`The targets total 95.00%. They must total 100%. <a href="/categories" class="link">Categories</a>`,
		`Small cap has no default ETF. <a href="/etfs" class="link">ETFs</a>`,
		`AGGH has no stored price yet. <a href="/" class="link">Prices</a>`,
	)
	assertNotContains(t, body, "To invest")
}
