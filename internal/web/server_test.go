package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mcrors/glidepath/internal/store"
)

// newTestServer returns the app handler on a real store in a temp folder,
// and the buffer that holds its JSON log.
func newTestServer(t *testing.T) (http.Handler, *store.Store, *bytes.Buffer) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "glidepath.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	var logBuf bytes.Buffer
	h, err := New(Options{
		Store:   st,
		Logger:  slog.New(slog.NewJSONHandler(&logBuf, nil)),
		Version: "v-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, st, &logBuf
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestDashboard(t *testing.T) {
	h, _, _ := newTestServer(t)
	rec := get(h, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"No purchases yet",
		"Glidepath v-test",
		`href="/static/app.css"`,
		`src="/static/htmx.min.js"`,
		`id="flash"`,
		`aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestHealthz(t *testing.T) {
	h, st, _ := newTestServer(t)

	if rec := get(h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("open store: status = %d, want 200", rec.Code)
	}

	st.Close()
	if rec := get(h, "/healthz"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("closed store: status = %d, want 503", rec.Code)
	}
}

func TestStaticFiles(t *testing.T) {
	h, _, _ := newTestServer(t)
	tests := []struct {
		path, contentType string
	}{
		{"/static/app.css", "text/css"},
		{"/static/htmx.min.js", "javascript"},
	}
	for _, tt := range tests {
		rec := get(h, tt.path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", tt.path, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, tt.contentType) {
			t.Errorf("%s: Content-Type = %q, want it to contain %q", tt.path, ct, tt.contentType)
		}
	}
}

func TestUnknownPathIsNotFound(t *testing.T) {
	h, _, _ := newTestServer(t)
	for _, path := range []string{"/nope", "/static/missing.css"} {
		if rec := get(h, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}

func TestRequestLog(t *testing.T) {
	h, _, logBuf := newTestServer(t)

	get(h, "/")
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("GET / gave %d log lines, want 1:\n%s", len(lines), logBuf)
	}
	for _, want := range []string{`"method":"GET"`, `"path":"/"`, `"status":200`, `"duration_ms":`} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("log line %s does not contain %s", lines[0], want)
		}
	}

	logBuf.Reset()
	get(h, "/healthz")
	get(h, "/static/app.css")
	if logBuf.Len() != 0 {
		t.Errorf("/healthz and /static/ wrote log lines:\n%s", logBuf)
	}

	get(h, "/nope")
	if !strings.Contains(logBuf.String(), `"status":404`) {
		t.Errorf("404 not logged with its status:\n%s", logBuf)
	}
}

func htmxGet(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("HX-Request", "true")
	h.ServeHTTP(rec, req)
	return rec
}

func TestHTMXGetsPartial(t *testing.T) {
	h, _, _ := newTestServer(t)

	full := get(h, "/").Body.String()
	if !strings.Contains(full, "<html") || !strings.Contains(full, `id="price-status"`) {
		t.Error("normal request: not the full page with the card")
	}

	rec := htmxGet(h, "/")
	part := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("htmx request: status %d", rec.Code)
	}
	if strings.Contains(part, "<html") || strings.Contains(part, "No purchases yet") {
		t.Error("htmx request: got more than the partial")
	}
	if !strings.Contains(part, `id="price-status"`) {
		t.Error("htmx request: the partial has no price status card")
	}
}

func TestServerErrorOnHTMXGoesToFlash(t *testing.T) {
	h, st, logBuf := newTestServer(t)
	st.Close() // the dashboard handler now fails

	rec := htmxGet(h, "/")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("HX-Retarget"); got != "#flash" {
		t.Errorf("HX-Retarget = %q, want #flash", got)
	}
	if got := rec.Header().Get("HX-Reswap"); got != "innerHTML" {
		t.Errorf("HX-Reswap = %q, want innerHTML", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "alert-error") || !strings.Contains(body, serverErrorText) {
		t.Errorf("body is not the error banner: %s", body)
	}
	if !strings.Contains(logBuf.String(), "request failed") {
		t.Error("the error was not logged")
	}

	// A normal request gets plain text and no htmx headers.
	rec = get(h, "/")
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("HX-Retarget") != "" {
		t.Errorf("normal request: status %d, HX-Retarget %q", rec.Code, rec.Header().Get("HX-Retarget"))
	}
}

func TestCrossSiteWriteIsRejected(t *testing.T) {
	h, _, _ := newTestServer(t)
	send := func(method, site string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/", nil)
		req.Header.Set("Sec-Fetch-Site", site)
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if code := send(method, "cross-site"); code != http.StatusForbidden {
			t.Errorf("%s cross-site: status %d, want 403", method, code)
		}
		// Same origin passes the check. "/" has no POST route, so the mux
		// answers 405, not 403.
		if code := send(method, "same-origin"); code == http.StatusForbidden {
			t.Errorf("%s same-origin: status 403, want it to pass the check", method)
		}
	}
	if code := send(http.MethodGet, "cross-site"); code != http.StatusOK {
		t.Errorf("GET cross-site: status %d, want 200", code)
	}
}

func TestLayoutHasHTMXConfig(t *testing.T) {
	h, _, _ := newTestServer(t)
	body := get(h, "/").Body.String()
	for _, want := range []string{`name="htmx-config"`, `"code":"422","swap":true`, `"code":"5..","swap":true`} {
		if !strings.Contains(body, want) {
			t.Errorf("layout does not contain %s", want)
		}
	}
}

func TestThemeSwitch(t *testing.T) {
	h, _, _ := newTestServer(t)
	body := get(h, "/").Body.String()
	// theme.js loads with no defer, before htmx, so a saved choice
	// applies before the page paints.
	theme := strings.Index(body, `<script src="/static/theme.js"></script>`)
	htmx := strings.Index(body, `src="/static/htmx.min.js"`)
	if theme < 0 || theme > htmx {
		t.Error("theme.js does not load first, with no defer")
	}
	assertContains(t, body, `onclick="glidepathToggleTheme()"`, "theme-icon-light", "theme-icon-dark")

	rec := get(h, "/static/theme.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "glidepathToggleTheme") {
		t.Errorf("/static/theme.js: status %d", rec.Code)
	}
}

func TestConfirmDialog(t *testing.T) {
	h, _, _ := newTestServer(t)
	body := get(h, "/").Body.String()
	assertContains(t, body, `<dialog id="confirm-dialog" class="modal">`, "data-confirm-question", "data-confirm-ok",
		`<script src="/static/confirm.js" defer></script>`)
	if rec := get(h, "/static/confirm.js"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "htmx:confirm") {
		t.Errorf("/static/confirm.js: status %d", rec.Code)
	}
}
