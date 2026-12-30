package prices

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/mcrors/glidepath/internal/value"
)

var update = flag.Bool("update", false, "save the live EODHD response as testdata/eodhd_eod.json")

// TestEODHDLive calls the real EODHD API one time. It runs only with
// EODHD_LIVE=1 and a key in GLIDEPATH_EODHD_API_KEY; use make test-live.
// Each run uses 1 of the 20 calls that the free plan allows each day.
func TestEODHDLive(t *testing.T) {
	key := os.Getenv("GLIDEPATH_EODHD_API_KEY")
	if os.Getenv("EODHD_LIVE") != "1" || key == "" {
		t.Skip("set EODHD_LIVE=1 and GLIDEPATH_EODHD_API_KEY to call the real API")
	}

	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	to := value.Today(berlin)
	from := to.AddDays(-14)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := NewEODHD(key)
	body, err := c.fetch(ctx, vwce, from, to)
	if err != nil {
		t.Fatal(err)
	}

	// The fields that the client depends on.
	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("response is not a JSON array of objects: %v", err)
	}
	if len(rows) == 0 {
		t.Fatalf("no rows for %s from %s to %s", vwce, from, to)
	}
	for i, r := range rows {
		if _, ok := r["date"].(string); !ok {
			t.Errorf("row %d: no string field \"date\": %v", i, r)
		}
		if _, ok := r["close"].(float64); !ok {
			t.Errorf("row %d: no number field \"close\": %v", i, r)
		}
	}

	prices, err := parseEOD(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range prices {
		if p.Date.Before(from) || p.Date.After(to) {
			t.Errorf("price date %s is outside %s to %s", p.Date, from, to)
		}
	}
	t.Logf("%d rows for %s, %s %s to %s %s", len(prices), vwce,
		prices[0].Date, prices[0].Close.Format(4),
		prices[len(prices)-1].Date, prices[len(prices)-1].Close.Format(4))

	if *update {
		if err := os.WriteFile("testdata/eodhd_eod.json", body, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("saved testdata/eodhd_eod.json")
	}
}
