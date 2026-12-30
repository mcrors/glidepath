package web

import (
	"net/http"

	"github.com/mcrors/glidepath/internal/value"
)

// dashboardData is the data of the dashboard page.
type dashboardData struct {
	pageData
	Prices priceStatusCard
}

// priceStatusCard shows how current the stored prices are, and whether
// the last fetch failed.
type priceStatusCard struct {
	FetchOff bool   // no EODHD API key
	LastRun  string // "" before the first run
	Failures []FetchFailure
	Rows     []priceRow
}

type priceRow struct {
	Ticker   string
	Name     string
	HasPrice bool
	Close    string
	Date     string
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	card, err := s.priceStatusCard(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.page(w, r, "dashboard", "price-status", dashboardData{
		pageData: s.newPageData("/"),
		Prices:   card,
	})
}

func (s *Server) priceStatusCard(r *http.Request) (priceStatusCard, error) {
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		return priceStatusCard{}, err
	}
	latest, err := s.store.LatestPrices(r.Context())
	if err != nil {
		return priceStatusCard{}, err
	}

	var card priceStatusCard
	for _, e := range etfs {
		row := priceRow{Ticker: e.Ticker, Name: e.Name}
		if p, ok := latest[e.ID]; ok {
			row.HasPrice = true
			row.Close = formatPrice(p.Close)
			row.Date = p.Date.String()
		}
		card.Rows = append(card.Rows, row)
	}

	if s.fetchStatus == nil {
		card.FetchOff = true
		return card, nil
	}
	status := s.fetchStatus()
	if !status.LastRun.IsZero() {
		card.LastRun = status.LastRun.In(s.loc).Format("2006-01-02 15:04")
	}
	card.Failures = status.Failures
	return card, nil
}

// formatPrice shows a price per unit with 4 decimals, as DEGIRO and EODHD
// can have more than 2.
func formatPrice(m value.Money) string {
	return "€" + m.Format(4)
}
