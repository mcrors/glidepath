package web

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/mcrors/glidepath/internal/domain"
)

// spreadPage is the data of the spread page.
type spreadPage struct {
	pageData
	Amount string // the amount as typed, from ?amount=
	Result spreadView
}

// spreadView is the result block. Exactly one of Empty, Message,
// Problems and Lines decides what it shows.
type spreadView struct {
	Empty    bool   // no amount yet
	Message  string // the amount is not a valid number
	Problems []problemView
	Warnings []string
	Lines    []spreadLineView
	Invested string
	Leftover string
}

type spreadLineView struct {
	Category  string
	Ticker    string
	Price     string
	PriceDate string
	Units     int64
	Cost      string
}

// problemView is one problem that stops the spread, with a link to the
// page that fixes it.
type problemView struct {
	Text     string
	Link     string
	LinkText string
}

// spreadPage shows the page. With ?amount=, it also shows the result, so a
// reload or a link keeps the amount.
func (s *Server) spreadPage(w http.ResponseWriter, r *http.Request) {
	view, err := s.spreadView(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "spread", spreadPage{
		pageData: s.newPageData("/spread"),
		Amount:   queryForm(r).Get("amount"),
		Result:   view,
	})
}

// spreadResult answers with the result block only. It always answers 200,
// also for an amount that is not valid: the spread is a calculation, not
// a saved form.
func (s *Server) spreadResult(w http.ResponseWriter, r *http.Request) {
	view, err := s.spreadView(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "spread", "spread-result", http.StatusOK, view)
}

// spreadView reads the amount, loads the inputs and calls domain.Spread.
func (s *Server) spreadView(r *http.Request) (spreadView, error) {
	f := queryForm(r)
	if f.Get("amount") == "" {
		return spreadView{Empty: true}, nil
	}
	amount := f.money("amount")
	if msg, bad := f.Errors["amount"]; bad {
		return spreadView{Message: msg}, nil
	}

	ctx := r.Context()
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		return spreadView{}, err
	}
	etfs, err := s.store.ListETFs(ctx)
	if err != nil {
		return spreadView{}, err
	}
	purchases, err := s.store.ListPurchases(ctx)
	if err != nil {
		return spreadView{}, err
	}
	latest, err := s.store.LatestPrices(ctx)
	if err != nil {
		return spreadView{}, err
	}

	result, err := domain.Spread(amount, categories, etfs, domain.UnitsHeld(purchases), latest)
	var spreadErr *domain.SpreadError
	switch {
	case errors.As(err, &spreadErr):
		return spreadView{Problems: problemViews(spreadErr.Problems, categories, etfs)}, nil
	case err != nil:
		return spreadView{}, err
	}

	categoryNames := make(map[int64]string, len(categories))
	for _, c := range categories {
		categoryNames[c.ID] = c.Name
	}
	tickers := make(map[int64]string, len(etfs))
	for _, e := range etfs {
		tickers[e.ID] = e.Ticker
	}

	view := spreadView{
		Warnings: result.Warnings,
		Invested: formatAmount(amount - result.Leftover),
		Leftover: formatAmount(result.Leftover),
	}
	for _, l := range result.Lines {
		view.Lines = append(view.Lines, spreadLineView{
			Category:  categoryNames[l.CategoryID],
			Ticker:    tickers[l.ETFID],
			Price:     formatPrice(l.Price.Close),
			PriceDate: l.Price.Date.String(),
			Units:     l.Units,
			Cost:      formatAmount(l.Cost),
		})
	}
	return view, nil
}

// problemViews turns the problems of a spread into texts with links.
func problemViews(problems []domain.SpreadProblem, categories []domain.Category, etfs []domain.ETF) []problemView {
	categoryNames := make(map[int64]string, len(categories))
	for _, c := range categories {
		categoryNames[c.ID] = c.Name
	}
	tickers := make(map[int64]string, len(etfs))
	for _, e := range etfs {
		tickers[e.ID] = e.Ticker
	}

	views := make([]problemView, 0, len(problems))
	for _, p := range problems {
		switch p.Kind {
		case domain.ProblemAmount:
			views = append(views, problemView{Text: "Enter an amount greater than 0."})
		case domain.ProblemTargets:
			views = append(views, problemView{
				Text: fmt.Sprintf("The targets total %s%%. They must total 100%%.", formatBP(p.TotalBP)),
				Link: "/categories", LinkText: "Categories",
			})
		case domain.ProblemNoDefault:
			views = append(views, problemView{
				Text: fmt.Sprintf("%s has no default ETF.", categoryNames[p.CategoryID]),
				Link: "/etfs", LinkText: "ETFs",
			})
		case domain.ProblemNoPrice:
			views = append(views, problemView{
				Text: fmt.Sprintf("%s has no stored price yet.", tickers[p.ETFID]),
				Link: "/", LinkText: "Prices",
			})
		}
	}
	return views
}
