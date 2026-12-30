package web

import (
	"html"
	"net/http"
	"strings"
	"testing"
)

// seedSeptember is the PRD September example of GP-21: 20 units at €5.00,
// then 18 units at €5.50 with a €1 fee, and a close of €5.25.
var seedSeptember = []string{
	"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Whole market', 10000)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-03-02', 20, 50000, 0)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-07-01', 18, 55000, 10000)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-09-30', 52500)",
}

// statOf returns the HTML of one stat block, from its title to its end.
func statOf(t *testing.T, body, title string) string {
	t.Helper()
	i := strings.Index(body, `<div class="stat-title">`+title+`</div>`)
	if i < 0 {
		t.Fatalf("no stat %q in:\n%s", title, body)
	}
	end := strings.Index(body[i:], "</div>\n      </div>")
	return body[i : i+end]
}

func TestDashboardPRDSeptemberExample(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil, seedSeptember...), "/"), http.StatusOK)

	assertContains(t, statOf(t, body, "Paid in"), "€200.00")
	assertContains(t, statOf(t, body, "Current value"), "€199.50")
	assertContains(t, statOf(t, body, "Gain"), "−€0.50", "text-error")
	assertContains(t, statOf(t, body, "Gain %"), "−0.25%", "text-error")
	assertNotContains(t, body, "No purchases yet")

	// The ETF table. It has no latest close: the price status card shows it.
	etf := lineOf(t, body, "VWCE")
	assertContains(t, etf, ">38<", "€200.00", "€199.50", "−€0.50", "−0.25%")
	assertNotContains(t, etf, "€5.2500")
}

func TestDashboardPositiveGainAndCategories(t *testing.T) {
	// The PRD spread example: €7,000, €1,500 and €1,500 now, bought at the
	// same prices, so each category has a gain of zero, except that the
	// whole-market ETF was bought cheaper.
	seed := append(append([]string(nil), seedPRDExample...),
		"UPDATE purchases SET price = 900000 WHERE etf_id = 1", // paid €6,300 for €7,000
	)
	// html/template writes "+" as "&#43;". The browser shows "+".
	body := html.UnescapeString(wantStatus(t, get(dashboardServer(t, nil, seed...), "/"), http.StatusOK))

	assertContains(t, statOf(t, body, "Paid in"), "€9,300.00")
	assertContains(t, statOf(t, body, "Current value"), "€10,000.00")
	assertContains(t, statOf(t, body, "Gain"), "+€700.00", "text-success")
	assertContains(t, statOf(t, body, "Gain %"), "+7.53%", "text-success")

	// Category rows: name, paid in, value, gain, gain %, now, target,
	// difference.
	row := func(name string) string {
		i := strings.Index(body, "<td>"+name+"</td>")
		if i < 0 {
			t.Fatalf("no category row %s", name)
		}
		return body[i : i+strings.Index(body[i:], "</tr>")]
	}
	assertContains(t, row("Whole market"), "€6,300.00", "€7,000.00", "+€700.00", "+11.11%", "70.00%", "60.00%", "+10.00 pp")
	assertContains(t, row("Small cap"), "€1,500.00", "€0.00", "0.00%", "15.00%", "15.00%", "0.00 pp")
	assertContains(t, row("Bonds"), "15.00%", "25.00%", "−10.00 pp")
}

func TestDashboardGainPctWithNoPaidIn(t *testing.T) {
	// Bonds have no purchases: paid in €0, so gain % has no meaning.
	seed := append(append([]string(nil), seedSeptember...),
		"UPDATE categories SET target_bp = 7500 WHERE id = 1",
		"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Bonds', 2500)",
	)
	body := wantStatus(t, get(dashboardServer(t, nil, seed...), "/"), http.StatusOK)
	i := strings.Index(body, "<td>Bonds</td>")
	if i < 0 {
		t.Fatal("no Bonds row")
	}
	bonds := body[i : i+strings.Index(body[i:], "</tr>")]
	assertContains(t, bonds, "€0.00", "–", "0.00%", "25.00%", "−25.00 pp")
}

func TestDashboardETFWithNoPrice(t *testing.T) {
	seed := append(append([]string(nil), seedSeptember...), "DELETE FROM prices")
	body := wantStatus(t, get(dashboardServer(t, nil, seed...), "/"), http.StatusOK)
	assertContains(t, body,
		"Performance needs a price for each ETF that you hold.",
		`VWCE has no stored price yet. <a href="#price-status" class="link">Prices</a>`,
		`id="price-status"`, // the price status card still shows
	)
	assertNotContains(t, body, `<div class="stat-title">Paid in</div>`)
}

func TestDashboardNoPurchases(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil, seedETFs...), "/"), http.StatusOK)
	assertContains(t, body, "No purchases yet")
	assertNotContains(t, body, `<div class="stat-title">Paid in</div>`)
}

func TestSignedFormats(t *testing.T) {
	for in, want := range map[int64]string{2460: "+24.60", -25: "−0.25", 0: "0.00", -1000: "−10.00"} {
		if got := signedBP(in); got != want {
			t.Errorf("signedBP(%d) = %q, want %q", in, got, want)
		}
	}
}
