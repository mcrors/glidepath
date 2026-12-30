package web

import (
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mcrors/glidepath/internal/store"
)

var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return loc
}()

// dashboardServer returns the app handler on a real store. Each SQL
// statement in seed runs before the first request. status is the fetch
// status function; nil means price fetch is off.
func dashboardServer(t *testing.T, status func() FetchStatus, seed ...string) http.Handler {
	t.Helper()
	return serverWith(t, Options{FetchStatus: status}, seed...)
}

// serverWith returns the app handler on a real store, with the fetch
// status and the price check of opts. Each SQL statement in seed runs
// before the first request.
func serverWith(t *testing.T, opts Options, seed ...string) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "glidepath.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	if len(seed) > 0 {
		db, err := sql.Open("sqlite", "file:"+path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range seed {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}

	opts.Store = st
	opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	opts.Version = "v-test"
	opts.Location = berlin
	h, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// priceCard returns the HTML of the price status card on the dashboard.
func priceCard(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := get(h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	i := strings.Index(body, `id="price-status"`)
	if i < 0 {
		t.Fatal("dashboard has no price status card")
	}
	return body[i:]
}

func assertContains(t *testing.T, html string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(html, w) {
			t.Errorf("card does not contain %q", w)
		}
	}
}

func assertNotContains(t *testing.T, html string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(html, u) {
			t.Errorf("card contains %q", u)
		}
	}
}

func noFailures() FetchStatus {
	return FetchStatus{LastRun: time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)}
}

var seedETFs = []string{
	"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Whole market', 10000)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (2, 'IUSN', 'World Small Cap', 'XETRA', 1)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-12-28', 1700000)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-12-29', 1721600)",
}

func TestPriceCardNoETFs(t *testing.T) {
	card := priceCard(t, dashboardServer(t, noFailures))
	assertContains(t, card, "No ETFs yet")
	assertNotContains(t, card, "<table", "Price fetch is off")
}

func TestPriceCardRows(t *testing.T) {
	card := priceCard(t, dashboardServer(t, noFailures, seedETFs...))
	assertContains(t, card,
		"VWCE", "FTSE All-World", "€172.1600", "2026-12-29",
		"IUSN", "No price yet",
		// 21:00 UTC is 22:00 in Berlin.
		"Last fetch: 2026-12-30 22:00",
	)
	assertNotContains(t, card, "2026-12-28", "alert-error", "No ETFs yet")
}

func TestPriceCardNoRunYet(t *testing.T) {
	card := priceCard(t, dashboardServer(t, func() FetchStatus { return FetchStatus{} }))
	assertContains(t, card, "No fetch yet")
}

func TestPriceCardFailedRun(t *testing.T) {
	status := func() FetchStatus {
		s := noFailures()
		s.Failures = []FetchFailure{
			{Ticker: "IUSN", Err: "eodhd IUSN.XETRA: status 500: <b>down</b>"},
			{Err: "database is locked"}, // a failed run with no ticker
		}
		return s
	}
	card := priceCard(t, dashboardServer(t, status, seedETFs...))
	assertContains(t, card,
		"alert-error",
		"The last fetch failed for 2 ETFs.",
		"IUSN",
		"status 500: &lt;b&gt;down&lt;/b&gt;", // escaped, not HTML
		"database is locked",
	)
	assertNotContains(t, card, "<b>down</b>")
}

func TestPriceCardFetchOff(t *testing.T) {
	card := priceCard(t, dashboardServer(t, nil, seedETFs...))
	assertContains(t, card, "Price fetch is off: no EODHD API key", "€172.1600")
	assertNotContains(t, card, "Last fetch", "No fetch yet")
}

func TestDashboardPurchasesCard(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil, seedETFs...), "/"), http.StatusOK)
	assertContains(t, body, "No purchases yet")

	h := dashboardServer(t, nil, append(seedETFs,
		"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-03-02', 10, 984567, 0)",
		"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (2, '2026-03-02', 5, 984567, 0)",
	)...)
	body = wantStatus(t, get(h, "/"), http.StatusOK)
	assertContains(t, body, "2 purchases logged", `href="/purchases" class="btn`)
	assertNotContains(t, body, "No purchases yet")
}
