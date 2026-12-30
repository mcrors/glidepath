package prices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

const testKey = "test-key-123"

var vwce = Symbol{Ticker: "VWCE", Exchange: "XETRA"}

func date(t *testing.T, s string) value.Date {
	t.Helper()
	d, err := value.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// serve starts a server that answers every request with status and body,
// and returns a client that uses it.
func serve(t *testing.T, status int, body string) (*EODHD, *http.Request) {
	t.Helper()
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	c := NewEODHD(testKey)
	c.baseURL = srv.URL
	return c, &got
}

func closingPrices(t *testing.T, c *EODHD) ([]domain.Price, error) {
	t.Helper()
	return c.ClosingPrices(context.Background(), vwce, date(t, "2026-12-01"), date(t, "2026-12-29"))
}

func TestClosesRequest(t *testing.T) {
	c, req := serve(t, http.StatusOK, "[]")
	if _, err := closingPrices(t, c); err != nil {
		t.Fatal(err)
	}

	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.URL.Path != "/api/eod/VWCE.XETRA" {
		t.Errorf("path = %s, want /api/eod/VWCE.XETRA", req.URL.Path)
	}
	q := req.URL.Query()
	for key, want := range map[string]string{
		"from":      "2026-12-01",
		"to":        "2026-12-29",
		"fmt":       "json",
		"api_token": testKey,
	} {
		if got := q.Get(key); got != want {
			t.Errorf("query %s = %q, want %q", key, got, want)
		}
	}
}

func TestClosesFixture(t *testing.T) {
	body, err := os.ReadFile("testdata/eodhd_eod.json")
	if err != nil {
		t.Fatalf("read fixture: %v (run make test-live UPDATE=1 to create it)", err)
	}
	c, _ := serve(t, http.StatusOK, string(body))
	got, err := closingPrices(t, c)
	if err != nil {
		t.Fatal(err)
	}

	// Decode the fixture a second way and compare each close as text, so a
	// rounding error in the client shows up.
	var rows []struct {
		Date  string      `json:"date"`
		Close json.Number `json:"close"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("fixture has no rows")
	}
	if len(got) != len(rows) {
		t.Fatalf("got %d prices, fixture has %d rows", len(got), len(rows))
	}
	for i, r := range rows {
		want, err := parseClose(r.Close)
		if err != nil {
			t.Fatal(err)
		}
		if got[i].Date.String() != r.Date || got[i].Close != want {
			t.Errorf("row %d = %s %s, want %s %s", i, got[i].Date, got[i].Close.Format(4), r.Date, r.Close)
		}
		if i > 0 && !got[i-1].Date.Before(got[i].Date) {
			t.Errorf("rows %d and %d are not in date order", i-1, i)
		}
	}
}

func TestClosesSortsAndSkipsNonPositive(t *testing.T) {
	c, _ := serve(t, http.StatusOK, `[
		{"date":"2026-12-29","open":1,"close":101.5,"adjusted_close":101.5},
		{"date":"2026-12-23","close":0},
		{"date":"2026-12-22","close":100.25}
	]`)
	got, err := closingPrices(t, c)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Price{
		{Date: date(t, "2026-12-22"), Close: 1002500},
		{Date: date(t, "2026-12-29"), Close: 1015000},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestClosesEmpty(t *testing.T) {
	c, _ := serve(t, http.StatusOK, "[]")
	got, err := closingPrices(t, c)
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want no prices and no error", got, err)
	}
}

func TestClosesBadBody(t *testing.T) {
	for _, body := range []string{
		`{"error":"not an array"}`,
		`[{"date":"29-12-2026","close":1}]`,
		`[{"date":"2026-12-29","close":1e2}]`,
	} {
		c, _ := serve(t, http.StatusOK, body)
		if _, err := closingPrices(t, c); err == nil {
			t.Errorf("body %s: no error", body)
		}
	}
}

func TestClosesStatusErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		c, _ := serve(t, status, "Invalid token "+testKey)
		_, err := closingPrices(t, c)
		if err == nil {
			t.Errorf("status %d: no error", status)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, fmt.Sprintf("status %d", status)) {
			t.Errorf("status %d: error %q does not name the status", status, msg)
		}
		if strings.Contains(msg, testKey) {
			t.Errorf("status %d: error contains the API key: %q", status, msg)
		}
	}
}

func TestClosesTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // never answer
	}))
	defer srv.Close()
	c := NewEODHD(testKey)
	c.baseURL = srv.URL

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.ClosingPrices(ctx, vwce, date(t, "2026-12-01"), date(t, "2026-12-29"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", err)
	}
	if err != nil && strings.Contains(err.Error(), testKey) {
		t.Errorf("error contains the API key: %q", err)
	}
}

func TestConnectionErrorHasNoAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // nothing listens on this address now

	c := NewEODHD(testKey)
	c.baseURL = srv.URL
	_, err := closingPrices(t, c)
	if err == nil {
		t.Fatal("no error")
	}
	if strings.Contains(err.Error(), testKey) {
		t.Errorf("error contains the API key: %q", err)
	}
	if !strings.Contains(err.Error(), "REDACTED") {
		t.Errorf("error %q does not show where the key was removed", err)
	}
}

func TestParseClose(t *testing.T) {
	tests := []struct {
		in   string
		want value.Money
	}{
		{"98.4567", 984567},
		{"100", 1000000},
		{"100.5", 1005000},
		// More than 4 decimals: round half away from zero.
		{"98.456749", 984567},
		{"98.45675", 984568},
		{"98.456751", 984568},
		{"98.99995", 990000},
		{"-0.00005", -1},
	}
	for _, tt := range tests {
		got, err := parseClose(json.Number(tt.in))
		if err != nil {
			t.Errorf("parseClose(%s) error: %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseClose(%s) = %d, want %d", tt.in, got, tt.want)
		}
	}

	if _, err := parseClose(json.Number("1.5e2")); !errors.Is(err, errExponent) {
		t.Errorf("parseClose(1.5e2) error = %v, want errExponent", err)
	}
}

func TestClosingPricesUnknownSymbol(t *testing.T) {
	body, err := os.ReadFile("testdata/eodhd_not_found.txt")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := serve(t, http.StatusNotFound, string(body))
	_, err = closingPrices(t, c)
	if !errors.Is(err, domain.ErrUnknownSymbol) {
		t.Errorf("error = %v, want domain.ErrUnknownSymbol", err)
	}

	// Other errors are not ErrUnknownSymbol.
	c, _ = serve(t, http.StatusInternalServerError, "down")
	if _, err := closingPrices(t, c); errors.Is(err, domain.ErrUnknownSymbol) {
		t.Errorf("status 500 gave ErrUnknownSymbol")
	}
}
