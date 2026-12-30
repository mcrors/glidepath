package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mcrors/glidepath/internal/value"
)

func purchase(date, etf, units, price, fee string) url.Values {
	return url.Values{"date": {date}, "etf": {etf}, "units": {units}, "price": {price}, "fee": {fee}}
}

var seedETFsOnly = append(append([]string(nil), seedCategories...),
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'AGGH', 'Global Agg', 'XETRA', 2, 1)",
)

func TestPurchasesPageWithNoETFs(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil, seedCategories...), "/purchases"), http.StatusOK)
	assertContains(t, body, "Add an ETF first", `href="/etfs"`)
	assertNotContains(t, body, `id="purchase-add-form"`)
}

func TestPurchasesPage(t *testing.T) {
	h := dashboardServer(t, nil, append(seedETFsOnly,
		"INSERT INTO purchases (id, etf_id, date, units, price, fee) VALUES (1, 1, '2026-03-02', 10, 984567, 15000)",
		"INSERT INTO purchases (id, etf_id, date, units, price, fee) VALUES (2, 2, '2026-07-15', 3, 1000000, 0)",
	)...)
	body := wantStatus(t, get(h, "/purchases"), http.StatusOK)

	// 10 × €98.4567 + €1.50 = €986.067, shown as €986.07.
	assertContains(t, rowOf(t, body, "purchase-1"), "2026-03-02", "VWCE", ">10<", "€98.4567", "€1.50", "€986.07")
	assertContains(t, rowOf(t, body, "purchase-2"), "2026-07-15", "AGGH", "€100.0000", "€300.00")
	// Newest first.
	if strings.Index(body, `id="purchase-2"`) > strings.Index(body, `id="purchase-1"`) {
		t.Error("purchases are not newest first")
	}
	assertContains(t, body, `id="purchase-add-form"`, `name="fee" value="0"`, `href="/purchases"`)
	// The date field starts with today.
	assertContains(t, body, `name="date" value="`+value.Today(berlin).String()+`"`)
}

func TestCreatePurchase(t *testing.T) {
	h := dashboardServer(t, nil, seedETFsOnly...)

	body := wantStatus(t, send(h, http.MethodPost, "/purchases", purchase("2026-03-02", "1", "10", "98,4567", "1.50")), http.StatusOK)
	assertSafeForHTMX(t, body)
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="purchase-table"`) {
		t.Errorf("response does not start with the table container:\n%s", body)
	}
	assertContains(t, rowOf(t, body, "purchase-1"), "VWCE", "€98.4567", "€986.07")
	assertContains(t, body, `id="purchase-add-form" hx-swap-oob="true"`)
}

func TestCreatePurchaseErrors(t *testing.T) {
	h := dashboardServer(t, nil, seedETFsOnly...)
	tests := []struct {
		fields      url.Values
		field, text string
	}{
		{purchase("2099-01-01", "1", "10", "98", "0"), "date", msgPurchaseFuture},
		{purchase("2026-02-30", "1", "10", "98", "0"), "date", "Enter a date as YYYY-MM-DD."},
		{purchase("2026-03-02", "", "10", "98", "0"), "etf", msgPurchaseETF},
		{purchase("2026-03-02", "9", "10", "98", "0"), "etf", msgPurchaseETF},
		{purchase("2026-03-02", "1", "0", "98", "0"), "units", msgPurchaseUnits},
		{purchase("2026-03-02", "1", "-2", "98", "0"), "units", msgPurchaseUnits},
		{purchase("2026-03-02", "1", "1.5", "98", "0"), "units", "Enter a whole number."},
		{purchase("2026-03-02", "1", "10", "0", "0"), "price", msgPurchasePrice},
		{purchase("2026-03-02", "1", "10", "98.12345", "0"), "price", "Use a maximum of 4 decimals."},
		{purchase("2026-03-02", "1", "10", "98", "-1"), "fee", msgPurchaseFee},
		{purchase("2026-03-02", "1", "10", "98", ""), "fee", "Enter an amount such as 98.45."},
	}
	for _, tt := range tests {
		rec := send(h, http.MethodPost, "/purchases", tt.fields)
		body := wantStatus(t, rec, http.StatusUnprocessableEntity)
		assertContains(t, body, tt.text)
		if got := rec.Header().Get("HX-Retarget"); got != "#purchase-add-form" {
			t.Errorf("%s: HX-Retarget = %q", tt.field, got)
		}
		// The form keeps the values that the owner typed.
		assertContains(t, body, `name="units" value="`+tt.fields.Get("units")+`"`, `name="price" value="`+tt.fields.Get("price")+`"`)
	}

	// Nothing was saved.
	body := wantStatus(t, get(h, "/purchases"), http.StatusOK)
	assertContains(t, body, "No purchases yet")
}

func TestEditCancelSaveDeletePurchase(t *testing.T) {
	h := dashboardServer(t, nil, append(seedETFsOnly,
		"INSERT INTO purchases (id, etf_id, date, units, price, fee) VALUES (1, 1, '2026-03-02', 10, 984567, 12345)",
	)...)

	// The edit row keeps all 4 decimals, so a save does not change them.
	body := wantStatus(t, get(h, "/purchases/1/edit"), http.StatusOK)
	assertContains(t, body, `name="date" value="2026-03-02"`, `<option value="1" selected>`,
		`name="units" value="10"`, `name="price" value="98.4567"`, `name="fee" value="1.2345"`)

	body = wantStatus(t, get(h, "/purchases/1"), http.StatusOK)
	assertContains(t, body, "VWCE", "€98.4567")

	body = wantStatus(t, send(h, http.MethodPut, "/purchases/1", purchase("2026-03-03", "2", "17", "100", "1.5")), http.StatusOK)
	assertSafeForHTMX(t, body)
	// 17 × €100 + €1.50, with a thousands separator.
	assertContains(t, rowOf(t, body, "purchase-1"), "2026-03-03", "AGGH", "€1,701.50")

	rec := send(h, http.MethodPut, "/purchases/1", purchase("2026-03-03", "2", "0", "100", "1.5"))
	body = wantStatus(t, rec, http.StatusUnprocessableEntity)
	assertContains(t, body, msgPurchaseUnits)
	if got := rec.Header().Get("HX-Retarget"); got != "#purchase-1" {
		t.Errorf("HX-Retarget = %q, want #purchase-1", got)
	}

	body = wantStatus(t, send(h, http.MethodDelete, "/purchases/1", nil), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, body, "No purchases yet")
}

func TestPurchaseNotFound(t *testing.T) {
	h := dashboardServer(t, nil, seedETFsOnly...)
	for _, rec := range []*httptest.ResponseRecorder{
		get(h, "/purchases/9"),
		get(h, "/purchases/9/edit"),
		send(h, http.MethodPut, "/purchases/9", purchase("2026-03-02", "1", "1", "1", "0")),
		send(h, http.MethodDelete, "/purchases/9", nil),
	} {
		assertContains(t, wantStatus(t, rec, http.StatusNotFound), msgPurchaseGone)
	}
}

func TestEditMoney(t *testing.T) {
	for in, want := range map[value.Money]string{
		15000:  "1.50",
		12345:  "1.2345",
		12300:  "1.23",
		984560: "98.456",
		0:      "0.00",
	} {
		if got := editMoney(in); got != want {
			t.Errorf("editMoney(%d) = %q, want %q", in, got, want)
		}
	}
}
