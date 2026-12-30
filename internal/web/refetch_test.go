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

// fakeRefetch returns its prices, or its error, and records the start
// date of each call.
type fakeRefetch struct {
	mu     sync.Mutex
	prices []domain.Price
	err    error
	froms  []string
}

func (f *fakeRefetch) refetch(_ context.Context, ticker, exchange string, from value.Date) ([]domain.Price, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.froms = append(f.froms, from.String())
	return f.prices, f.err
}

func refetchServer(t *testing.T, f *fakeRefetch, seed ...string) http.Handler {
	t.Helper()
	return serverWith(t, Options{PriceRefetch: f.refetch}, seed...)
}

// seedRefetch has VWCE with a purchase on 2026-03-02 and two stored
// prices: one with a wrong value, and a gap between them.
var seedRefetch = append(append([]string(nil), seedCategories...),
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'VWCE', 'FTSE All-World', 'XETRA', 1, 1)",
	"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'IWDA', 'MSCI World', 'XETRA', 1, 0)",
	"INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-03-02', 10, 1000000, 0)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-03-02', 1)",
	"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-12-29', 1721600)",
)

func priceList(t *testing.T, dates ...string) []domain.Price {
	var ps []domain.Price
	for i, d := range dates {
		pd, err := value.ParseDate(d)
		if err != nil {
			t.Fatal(err)
		}
		ps = append(ps, domain.Price{Date: pd, Close: value.Money(1700000 + i)})
	}
	return ps
}

func TestRefetchReplacesPrices(t *testing.T) {
	f := &fakeRefetch{}
	f.prices = priceList(t, "2026-03-02", "2026-03-03", "2026-12-30")
	h := refetchServer(t, f, seedRefetch...)

	body := wantStatus(t, send(h, http.MethodPost, "/etfs/1/refetch", nil), http.StatusOK)
	assertSafeForHTMX(t, body)
	assertContains(t, body, "Saved 3 prices for VWCE.", `<div id="etf-table"`)

	// From the first purchase.
	if len(f.froms) != 1 || f.froms[0] != "2026-03-02" {
		t.Errorf("calls from %v, want [2026-03-02]", f.froms)
	}
	// The wrong price is replaced, and the latest close is the new one.
	card := priceCard(t, h)
	assertContains(t, card, "VWCE", "2026-12-30")
	assertNotContains(t, card, "2026-12-29")
}

func TestRefetchWithNoPurchasesStartsThirtyDaysBack(t *testing.T) {
	f := &fakeRefetch{prices: priceList(t, "2026-12-29")}
	h := refetchServer(t, f, seedRefetch...)
	wantStatus(t, send(h, http.MethodPost, "/etfs/2/refetch", nil), http.StatusOK)

	want := (&Server{loc: berlin}).today().AddDays(-30).String()
	if len(f.froms) != 1 || f.froms[0] != want {
		t.Errorf("calls from %v, want [%s]", f.froms, want)
	}
}

func TestRefetchKeepsPricesOnFailure(t *testing.T) {
	tests := []struct {
		name   string
		fake   *fakeRefetch
		notice string
	}{
		{"no rows", &fakeRefetch{}, "EODHD returned no prices for VWCE.XETRA. The stored prices are unchanged."},
		{"error", &fakeRefetch{err: errors.New("eodhd: status 500")}, "The prices of VWCE could not be refetched. Try again later."},
		{"unknown symbol", &fakeRefetch{err: domain.ErrUnknownSymbol}, "The prices of VWCE could not be refetched. Try again later."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := refetchServer(t, tt.fake, seedRefetch...)
			body := wantStatus(t, send(h, http.MethodPost, "/etfs/1/refetch", nil), http.StatusOK)
			assertContains(t, body, tt.notice)
			// The stored prices stay.
			assertContains(t, priceCard(t, h), "2026-12-29")
		})
	}
}

func TestRefetchButton(t *testing.T) {
	// With price fetch on, each row has the button with its question.
	h := refetchServer(t, &fakeRefetch{}, seedRefetch...)
	body := wantStatus(t, get(h, "/etfs"), http.StatusOK)
	assertContains(t, rowOf(t, body, "etf-1"),
		`hx-post="/etfs/1/refetch"`,
		"Refetch all prices of VWCE from EODHD? This uses 1 API call.")

	// With price fetch off, no button, and the route says so.
	h = dashboardServer(t, nil, seedRefetch...)
	body = wantStatus(t, get(h, "/etfs"), http.StatusOK)
	assertNotContains(t, body, "Refetch prices")
	assertContains(t, wantStatus(t, send(h, http.MethodPost, "/etfs/1/refetch", nil), http.StatusConflict), msgRefetchOff)
}

func TestRefetchUnknownETF(t *testing.T) {
	h := refetchServer(t, &fakeRefetch{}, seedRefetch...)
	assertContains(t, wantStatus(t, send(h, http.MethodPost, "/etfs/9/refetch", nil), http.StatusNotFound), msgETFGone)
}
