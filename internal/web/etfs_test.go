package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func etf(ticker, name, exchange, category string) url.Values {
	return url.Values{"ticker": {ticker}, "name": {name}, "exchange": {exchange}, "category": {category}}
}

var seedCategories = []string{
	"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Whole market', 7500)",
	"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Bonds', 2500)",
}

// rowOf returns the HTML of one table row, from its id to the end of the
// row.
func rowOf(t *testing.T, body, id string) string {
	t.Helper()
	i := strings.Index(body, `id="`+id+`"`)
	if i < 0 {
		t.Fatalf("no row %s in:\n%s", id, body)
	}
	end := strings.Index(body[i:], "</tr>")
	return body[i : i+end]
}

func TestETFsPageWithNoCategories(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil), "/etfs"), http.StatusOK)
	assertContains(t, body, "Add a category first", `href="/categories"`)
	assertNotContains(t, body, `id="etf-add-form"`)
}

func TestETFsPage(t *testing.T) {
	h := dashboardServer(t, nil, append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	)...)
	body := wantStatus(t, get(h, "/etfs"), http.StatusOK)
	assertContains(t, body,
		"VWCE", "FTSE All-World", "Whole market", "Default",
		`id="etf-add-form"`, `name="exchange" value="XETRA"`,
		`<option value="2"`, "Bonds",
		`href="/etfs"`,
	)
}

func TestCreateETF(t *testing.T) {
	h := dashboardServer(t, nil, seedCategories...)

	body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf("vwce", "FTSE All-World", "xetra", "1")), http.StatusOK)
	assertSafeForHTMX(t, body)
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="etf-table"`) {
		t.Errorf("response does not start with the table container:\n%s", body)
	}
	row := rowOf(t, body, "etf-1")
	// Upper case, and the first ETF of the category is the default.
	assertContains(t, row, "VWCE", "XETRA", "Whole market", "Default")
	assertContains(t, body, `id="etf-add-form" hx-swap-oob="true"`)

	body = wantStatus(t, send(h, http.MethodPost, "/etfs", etf("IWDA", "MSCI World", "XETRA", "1")), http.StatusOK)
	assertNotContains(t, rowOf(t, body, "etf-2"), "Default")
}

func TestCreateETFErrors(t *testing.T) {
	h := dashboardServer(t, nil, append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	)...)
	tests := []struct {
		fields  url.Values
		message string
	}{
		{etf("", "Name", "XETRA", "1"), msgETFTicker},
		{etf("IWDA", "", "XETRA", "1"), msgETFName},
		{etf("IWDA", "Name", "", "1"), msgETFExchange},
		{etf("IWDA", "Name", "XETRA", ""), msgETFCategory},
		{etf("IWDA", "Name", "XETRA", "9"), msgETFCategory}, // no such category
		{etf("vwce", "Copy", "xetra", "2"), msgETFDuplicate},
	}
	for _, tt := range tests {
		rec := send(h, http.MethodPost, "/etfs", tt.fields)
		body := wantStatus(t, rec, http.StatusUnprocessableEntity)
		assertContains(t, body, tt.message)
		if got := rec.Header().Get("HX-Retarget"); got != "#etf-add-form" {
			t.Errorf("%v: HX-Retarget = %q", tt.fields, got)
		}
	}

	// The form keeps the values and the selected category.
	body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf("IWDA", "", "XETRA", "2")), http.StatusUnprocessableEntity)
	assertContains(t, body, `value="IWDA"`, `<option value="2" selected>`)
}

func TestEditCancelSaveETF(t *testing.T) {
	h := dashboardServer(t, nil, append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'AGGH', 'Global Agg', 'XETRA', 2, 1)",
	)...)

	body := wantStatus(t, get(h, "/etfs/1/edit"), http.StatusOK)
	assertContains(t, body, `name="ticker" value="VWCE"`, `<option value="1" selected>`, `hx-put="/etfs/1"`)

	body = wantStatus(t, get(h, "/etfs/1"), http.StatusOK)
	assertContains(t, body, "VWCE", "Whole market", "Default")

	// Move the default ETF of Whole market to Bonds: it stops being a
	// default.
	body = wantStatus(t, send(h, http.MethodPut, "/etfs/1", etf("VWCE", "Vanguard All-World", "XETRA", "2")), http.StatusOK)
	assertSafeForHTMX(t, body)
	row := rowOf(t, body, "etf-1")
	assertContains(t, row, "Vanguard All-World", "Bonds")
	assertNotContains(t, row, "Default")

	rec := send(h, http.MethodPut, "/etfs/2", etf("VWCE", "x", "XETRA", "2"))
	body = wantStatus(t, rec, http.StatusUnprocessableEntity)
	assertContains(t, body, msgETFDuplicate)
	if got := rec.Header().Get("HX-Retarget"); got != "#etf-2" {
		t.Errorf("HX-Retarget = %q, want #etf-2", got)
	}
}

func TestSetDefaultETF(t *testing.T) {
	h := dashboardServer(t, nil, append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'IWDA', 'MSCI World', 'XETRA', 1, 0)",
	)...)

	body := wantStatus(t, send(h, http.MethodPost, "/etfs/2/default", nil), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, rowOf(t, body, "etf-2"), "Default")
	vwce := rowOf(t, body, "etf-1")
	assertNotContains(t, vwce, "badge")
	assertContains(t, vwce, `hx-post="/etfs/1/default"`)
}

func TestETFNotFound(t *testing.T) {
	h := dashboardServer(t, nil, seedCategories...)
	for _, rec := range []*httptest.ResponseRecorder{
		get(h, "/etfs/9"),
		get(h, "/etfs/9/edit"),
		send(h, http.MethodPut, "/etfs/9", etf("X", "x", "XETRA", "1")),
		send(h, http.MethodPost, "/etfs/9/default", nil),
	} {
		assertContains(t, wantStatus(t, rec, http.StatusNotFound), msgETFGone)
	}
}
