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
	for _, path := range []string{"/nope", "/spread", "/static/missing.css"} {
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
