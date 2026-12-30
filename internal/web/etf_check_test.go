package web

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

// fakeCheck answers by ticker: VWCE and IWDA have prices, XXXX is unknown,
// EMPT has no rows, and DOWN fails. It counts the calls.
type fakeCheck struct {
	mu    sync.Mutex
	calls []string
}

func (c *fakeCheck) check(_ context.Context, ticker, exchange string) ([]domain.Price, error) {
	c.mu.Lock()
	c.calls = append(c.calls, ticker+"."+exchange)
	c.mu.Unlock()
	switch ticker {
	case "XXXX":
		return nil, domain.ErrUnknownSymbol
	case "EMPT":
		return nil, nil
	case "DOWN":
		return nil, errors.New("eodhd: status 500")
	}
	d, _ := value.ParseDate("2026-12-29")
	return []domain.Price{{Date: d, Close: 1721600}}, nil
}

func (c *fakeCheck) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

func checkServer(t *testing.T, seed ...string) (http.Handler, *fakeCheck) {
	t.Helper()
	fc := &fakeCheck{}
	h := serverWith(t, Options{PriceCheck: fc.check}, seed...)
	return h, fc
}

func TestAddETFWithKnownSymbolSavesPrices(t *testing.T) {
	h, fc := checkServer(t, seedCategories...)

	body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf("VWCE", "FTSE All-World", "XETRA", "1")), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, rowOf(t, body, "etf-1"), "VWCE")
	assertNotContains(t, body, msgETFNotChecked)
	if fc.count() != 1 || fc.calls[0] != "VWCE.XETRA" {
		t.Errorf("calls = %v, want [VWCE.XETRA]", fc.calls)
	}

	// The prices are saved, so the price status card shows them at once.
	card := priceCard(t, h)
	assertContains(t, card, "€172.1600", "2026-12-29")
	assertNotContains(t, card, "No price yet")
}

func TestAddETFCheckFailures(t *testing.T) {
	h, _ := checkServer(t, seedCategories...)
	tests := []struct {
		ticker, message string
	}{
		{"XXXX", "EODHD has no prices for XXXX.XETRA. Check the ticker and the exchange."},
		{"EMPT", "EODHD has no prices for EMPT.XETRA. Check the ticker and the exchange."},
		{"DOWN", msgETFCheckFailed},
	}
	for _, tt := range tests {
		body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf(tt.ticker, "Name", "XETRA", "1")), http.StatusUnprocessableEntity)
		assertContains(t, body, tt.message)
	}
	// Nothing was saved.
	assertContains(t, wantStatus(t, get(h, "/etfs"), http.StatusOK), "No ETFs yet")
}

func TestAddDuplicateETFMakesNoCall(t *testing.T) {
	h, fc := checkServer(t, append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	)...)
	body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf("VWCE", "Copy", "XETRA", "2")), http.StatusUnprocessableEntity)
	assertContains(t, body, msgETFDuplicate)
	if fc.count() != 0 {
		t.Errorf("a duplicate made %d calls, want 0", fc.count())
	}
}

func TestAddETFWithFetchOff(t *testing.T) {
	h := dashboardServer(t, nil, seedCategories...) // no PriceCheck
	body := wantStatus(t, send(h, http.MethodPost, "/etfs", etf("VWCE", "FTSE All-World", "XETRA", "1")), http.StatusOK)
	assertContains(t, body, msgETFNotChecked)
	assertContains(t, rowOf(t, body, "etf-1"), "VWCE")
}

func TestEditETFCheck(t *testing.T) {
	seed := append(seedCategories,
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
		"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-03-02', 990000)",
	)

	t.Run("name and category only: no call", func(t *testing.T) {
		h, fc := checkServer(t, seed...)
		wantStatus(t, send(h, http.MethodPut, "/etfs/1", etf("VWCE", "Vanguard All-World", "XETRA", "2")), http.StatusOK)
		if fc.count() != 0 {
			t.Errorf("calls = %v, want none", fc.calls)
		}
		// The stored price stays.
		assertContains(t, priceCard(t, h), "2026-03-02")
	})

	t.Run("new ticker: check and replace the prices", func(t *testing.T) {
		h, fc := checkServer(t, seed...)
		body := wantStatus(t, send(h, http.MethodPut, "/etfs/1", etf("IWDA", "MSCI World", "XETRA", "1")), http.StatusOK)
		assertSafeForHTMX(t, body)
		if fc.count() != 1 || fc.calls[0] != "IWDA.XETRA" {
			t.Errorf("calls = %v, want [IWDA.XETRA]", fc.calls)
		}
		card := priceCard(t, h)
		assertContains(t, card, "IWDA", "2026-12-29")
		assertNotContains(t, card, "2026-03-02") // the old symbol's price is gone
	})

	t.Run("unknown ticker: no change", func(t *testing.T) {
		h, _ := checkServer(t, seed...)
		rec := send(h, http.MethodPut, "/etfs/1", etf("XXXX", "Name", "XETRA", "1"))
		body := wantStatus(t, rec, http.StatusUnprocessableEntity)
		assertContains(t, body, "EODHD has no prices for XXXX.XETRA")
		if got := rec.Header().Get("HX-Retarget"); got != "#etf-1" {
			t.Errorf("HX-Retarget = %q, want #etf-1", got)
		}
		card := priceCard(t, h)
		assertContains(t, card, "VWCE", "2026-03-02")
	})

	t.Run("fetch off: save, remove old prices, show the notice", func(t *testing.T) {
		h := dashboardServer(t, nil, seed...)
		body := wantStatus(t, send(h, http.MethodPut, "/etfs/1", etf("IWDA", "MSCI World", "XETRA", "1")), http.StatusOK)
		assertContains(t, body, msgETFNotChecked)
		card := priceCard(t, h)
		assertContains(t, card, "IWDA", "No price yet")
	})
}
