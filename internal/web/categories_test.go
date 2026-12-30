package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// send makes an htmx request with form fields.
func send(h http.Handler, method, path string, fields url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(fields.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	h.ServeHTTP(rec, req)
	return rec
}

func category(name, target string) url.Values {
	return url.Values{"name": {name}, "target": {target}}
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) string {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, want, rec.Body)
	}
	return rec.Body.String()
}

const bannerText = "They must total 100% before the spread can run."

// assertSafeForHTMX fails if a response starts with a table row and also
// has an out-of-band swap. The HTML parser moves elements that follow
// table rows, so htmx would insert the out-of-band part in the wrong
// place.
func assertSafeForHTMX(t *testing.T, body string) {
	t.Helper()
	if strings.HasPrefix(strings.TrimSpace(body), "<tr") && strings.Contains(body, "hx-swap-oob") {
		t.Errorf("response starts with <tr> and has an out-of-band swap:\n%s", body)
	}
}

func TestCategoriesPage(t *testing.T) {
	h := dashboardServer(t, nil,
		"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Whole market', 6000)",
		"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Bonds', 2500)",
	)
	body := wantStatus(t, get(h, "/categories"), http.StatusOK)
	assertContains(t, body,
		"<html", "Whole market", "60.00%", "Bonds", "25.00%",
		"Targets total 85.00%. "+bannerText,
		`id="category-add-form"`,
		`href="/categories"`, // the nav link works
	)
	// Bonds sorts before Whole market.
	if strings.Index(body, "Bonds") > strings.Index(body, "Whole market") {
		t.Error("categories are not sorted by name")
	}
}

func TestCategoriesPageEmpty(t *testing.T) {
	body := wantStatus(t, get(dashboardServer(t, nil), "/categories"), http.StatusOK)
	assertContains(t, body, "No categories yet")
	assertNotContains(t, body, bannerText)
}

func TestCreateCategory(t *testing.T) {
	h := dashboardServer(t, nil)

	body := wantStatus(t, send(h, http.MethodPost, "/categories", category("Whole market", "60")), http.StatusOK)
	assertSafeForHTMX(t, body)
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="category-table"`) {
		t.Errorf("response does not start with the table container:\n%s", body)
	}
	assertContains(t, body,
		`id="category-1"`, "Whole market", "60.00%", // the new row in the table
		`id="target-banner" hx-swap-oob="true"`, "Targets total 60.00%",
		`id="category-add-form" hx-swap-oob="true"`, // an empty add form
	)
	assertNotContains(t, body, "<html")

	send(h, http.MethodPost, "/categories", category("Small cap", "15"))
	body = wantStatus(t, send(h, http.MethodPost, "/categories", category("Bonds", "25")), http.StatusOK)
	assertContains(t, body, `id="target-banner" hx-swap-oob="true"`)
	assertNotContains(t, body, bannerText) // 100%: the banner is empty
}

func TestCreateCategoryErrors(t *testing.T) {
	h := dashboardServer(t, nil, "INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 2500)")
	tests := []struct {
		name, target, message string
	}{
		{"", "10", msgCategoryName},
		{"Small cap", "101", "Enter a percentage from 0 to 100."},
		{"Small cap", "12.345", "Use a maximum of 2 decimals."},
		{"Bonds", "10", msgCategoryDuplicate},
	}
	for _, tt := range tests {
		rec := send(h, http.MethodPost, "/categories", category(tt.name, tt.target))
		body := wantStatus(t, rec, http.StatusUnprocessableEntity)
		if got := rec.Header().Get("HX-Retarget"); got != "#category-add-form" {
			t.Errorf("%q %q: HX-Retarget = %q", tt.name, tt.target, got)
		}
		// The form keeps the values that the owner typed.
		assertContains(t, body, tt.message, `value="`+tt.target+`"`)
	}
}

func TestEditCancelSaveCategory(t *testing.T) {
	h := dashboardServer(t, nil,
		"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 2500)",
		"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Whole market', 7000)",
	)

	body := wantStatus(t, get(h, "/categories/1/edit"), http.StatusOK)
	assertContains(t, body, `name="name" value="Bonds"`, `name="target" value="25.00"`, `hx-put="/categories/1"`)

	body = wantStatus(t, get(h, "/categories/1"), http.StatusOK)
	assertContains(t, body, "Bonds", "25.00%", `hx-get="/categories/1/edit"`)

	body = wantStatus(t, send(h, http.MethodPut, "/categories/1", category("Bond funds", "30")), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, body, `<div id="category-table"`, "Bond funds", "30.00%", "Whole market", `id="target-banner" hx-swap-oob="true"`)
	assertNotContains(t, body, bannerText) // 30 + 70 = 100

	rec := send(h, http.MethodPut, "/categories/1", category("Whole market", "30"))
	body = wantStatus(t, rec, http.StatusUnprocessableEntity)
	assertContains(t, body, msgCategoryDuplicate, `hx-put="/categories/1"`)
	if got := rec.Header().Get("HX-Retarget"); got != "#category-1" {
		t.Errorf("422 on save: HX-Retarget = %q, want #category-1", got)
	}
	assertSafeForHTMX(t, body)

	body = wantStatus(t, send(h, http.MethodPut, "/categories/1", category("Bonds", "")), http.StatusUnprocessableEntity)
	assertContains(t, body, "Enter a percentage from 0 to 100.")
}

func TestDeleteLastCategoryShowsEmptyRow(t *testing.T) {
	h := dashboardServer(t, nil, "INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 10000)")
	body := wantStatus(t, send(h, http.MethodDelete, "/categories/1", nil), http.StatusOK)
	assertContains(t, body, "No categories yet")
}

func TestDeleteCategory(t *testing.T) {
	h := dashboardServer(t, nil,
		"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 2500)",
		"INSERT INTO categories (id, name, target_bp) VALUES (2, 'Whole market', 7500)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 2)",
	)

	body := wantStatus(t, send(h, http.MethodDelete, "/categories/1", nil), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, body, `<div id="category-table"`, "Whole market", `id="target-banner" hx-swap-oob="true"`, "Targets total 75.00%")
	assertNotContains(t, body, "Bonds")

	rec := send(h, http.MethodDelete, "/categories/2", nil)
	body = wantStatus(t, rec, http.StatusConflict)
	assertContains(t, body, msgCategoryInUse)
	if rec.Header().Get("HX-Retarget") != "#flash" {
		t.Error("the in-use message does not go to #flash")
	}
}

func TestCategoryNotFound(t *testing.T) {
	h := dashboardServer(t, nil)
	for _, rec := range []*httptest.ResponseRecorder{
		get(h, "/categories/9"),
		get(h, "/categories/9/edit"),
		send(h, http.MethodPut, "/categories/9", category("X", "1")),
		send(h, http.MethodDelete, "/categories/9", nil),
	} {
		body := wantStatus(t, rec, http.StatusNotFound)
		assertContains(t, body, msgCategoryGone)
	}
	if rec := get(h, "/categories/abc/edit"); rec.Code != http.StatusNotFound {
		t.Errorf("non-numeric ID: status %d, want 404", rec.Code)
	}
}
