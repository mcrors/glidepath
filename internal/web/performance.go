package web

import (
	"errors"
	"net/http"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

// performanceView is the performance part of the dashboard.
type performanceView struct {
	HasPurchases bool
	NoPrice      []string // tickers of ETFs with units but no stored price
	Total        figuresView
	Categories   []categoryPerfRow
	ETFs         []etfPerfRow
}

// figuresView is paid in, value and gain as text.
type figuresView struct {
	PaidIn    string
	Value     string
	Gain      string
	GainPct   string // "–" when it has no meaning
	GainClass string // the text color of the gain: green, red, or none
}

type categoryPerfRow struct {
	Name string
	figuresView
	Allocation string // "69.27%", or "–"
	Target     string // "60.00%"
	Diff       string // "+9.27 pp", or "–"
}

// etfPerfRow has no latest close: the price status card on the same page
// shows it.
type etfPerfRow struct {
	Ticker string
	Name   string
	Units  int64
	figuresView
}

// performanceView loads the data and calls domain.CalcPerformance.
func (s *Server) performanceView(r *http.Request) (performanceView, error) {
	ctx := r.Context()
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		return performanceView{}, err
	}
	etfs, err := s.store.ListETFs(ctx)
	if err != nil {
		return performanceView{}, err
	}
	purchases, err := s.store.ListPurchases(ctx)
	if err != nil {
		return performanceView{}, err
	}
	if len(purchases) == 0 {
		return performanceView{}, nil
	}
	latest, err := s.store.LatestPrices(ctx)
	if err != nil {
		return performanceView{}, err
	}

	byID := make(map[int64]domain.ETF, len(etfs))
	for _, e := range etfs {
		byID[e.ID] = e
	}

	perf, err := domain.CalcPerformance(categories, etfs, purchases, latest)
	var perfErr *domain.PerformanceError
	switch {
	case errors.As(err, &perfErr):
		view := performanceView{HasPurchases: true}
		for _, id := range perfErr.ETFIDs {
			view.NoPrice = append(view.NoPrice, byID[id].Ticker)
		}
		return view, nil
	case err != nil:
		return performanceView{}, err
	}

	view := performanceView{HasPurchases: true, Total: toFiguresView(perf.Total)}
	names := make(map[int64]string, len(categories))
	for _, c := range categories {
		names[c.ID] = c.Name
	}
	for _, c := range perf.Categories {
		row := categoryPerfRow{
			Name:        names[c.CategoryID],
			figuresView: toFiguresView(c.Figures),
			Allocation:  "–",
			Target:      formatBP(c.TargetBP) + "%",
			Diff:        "–",
		}
		if c.HasAllocation {
			diff := c.AllocationBP - c.TargetBP
			row.Allocation = formatBP(c.AllocationBP) + "%"
			row.Diff = signedBP(diff) + " pp"
		}
		view.Categories = append(view.Categories, row)
	}
	for _, e := range perf.ETFs {
		etf := byID[e.ETFID]
		view.ETFs = append(view.ETFs, etfPerfRow{
			Ticker:      etf.Ticker,
			Name:        etf.Name,
			Units:       e.Units,
			figuresView: toFiguresView(e.Figures),
		})
	}
	return view, nil
}

func toFiguresView(f domain.Figures) figuresView {
	v := figuresView{
		PaidIn:    formatAmount(f.PaidIn),
		Value:     formatAmount(f.Value),
		Gain:      signedAmount(f.Gain),
		GainPct:   "–",
		GainClass: gainClass(f.Gain),
	}
	if f.HasGainBP {
		v.GainPct = signedBP(f.GainBP) + "%"
	}
	return v
}

// signedAmount shows a gain with its sign: "+€246.50", "−€0.50", "€0.00".
// The minus is the typographic minus sign, U+2212.
func signedAmount(m value.Money) string {
	switch {
	case m > 0:
		return "+" + formatAmount(m)
	case m < 0:
		return "−" + formatAmount(-m)
	}
	return formatAmount(m)
}

// signedBP shows basis points as a percentage with its sign: "+2.46",
// "−0.25", "0.00".
func signedBP(bp int64) string {
	switch {
	case bp > 0:
		return "+" + formatBP(bp)
	case bp < 0:
		return "−" + formatBP(-bp)
	}
	return formatBP(bp)
}

// gainClass is the text color of a gain: green above zero, red below.
func gainClass(gain value.Money) string {
	switch {
	case gain > 0:
		return "text-success"
	case gain < 0:
		return "text-error"
	}
	return ""
}
