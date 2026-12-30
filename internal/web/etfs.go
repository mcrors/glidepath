package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
)

const (
	msgETFTicker    = "Enter a ticker, such as VWCE."
	msgETFName      = "Enter a name."
	msgETFExchange  = "Enter an exchange, such as XETRA."
	msgETFCategory  = "Select a category."
	msgETFDuplicate = "An ETF with this ticker and exchange already exists."
	msgETFGone      = "This ETF no longer exists. Reload the page."

	msgETFUnknown     = "EODHD has no prices for %s.%s. Check the ticker and the exchange."
	msgETFCheckFailed = "The ticker could not be checked with EODHD. Try again later."
	msgETFNotChecked  = "The ticker was not checked, because price fetch is off."

	msgRefetchSaved   = "Saved %d prices for %s."
	msgRefetchEmpty   = "EODHD returned no prices for %s.%s. The stored prices are unchanged."
	msgRefetchFailed  = "The prices of %s could not be refetched. Try again later."
	msgRefetchOff     = "Price fetch is off, so prices cannot be refetched."
	refetchNewETFDays = 30 // as fetcher rule 4, for an ETF with no purchases

	// priceCheckTimeout keeps the form from a wait for the full timeout
	// of the EODHD client.
	priceCheckTimeout = 10 * time.Second

	defaultExchange = "XETRA"
)

// etfsPage is the data of the ETFs page.
type etfsPage struct {
	pageData
	Table etfTable
	Add   etfForm
}

// etfTable is the table container. Add, save and set default replace it.
type etfTable struct {
	Rows   []etfRow
	Notice string // shown above the table, such as "not checked"
}

type etfRow struct {
	ID         int64
	Ticker     string
	Name       string
	Exchange   string
	Category   string
	IsDefault  bool
	CanRefetch bool // false when price fetch is off
}

// etfForm is the add form (ID 0) or the edit form of one row.
type etfForm struct {
	ID         int64
	Ticker     string
	Name       string
	Exchange   string
	CategoryID int64
	Categories []domain.Category // the options of the select list
	Errors     map[string]string
	OOB        bool
}

// etfData reads the ETFs and the categories. It returns the table and
// the categories for the select lists.
func (s *Server) etfData(r *http.Request) (etfTable, []domain.Category, error) {
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		return etfTable{}, nil, err
	}
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		return etfTable{}, nil, err
	}
	names := make(map[int64]string, len(cs))
	for _, c := range cs {
		names[c.ID] = c.Name
	}
	table := etfTable{Rows: make([]etfRow, 0, len(etfs))}
	for _, e := range etfs {
		row := toETFRow(e, names[e.CategoryID])
		row.CanRefetch = s.refetch != nil
		table.Rows = append(table.Rows, row)
	}
	return table, cs, nil
}

func toETFRow(e domain.ETF, category string) etfRow {
	return etfRow{
		ID: e.ID, Ticker: e.Ticker, Name: e.Name, Exchange: e.Exchange,
		Category: category, IsDefault: e.IsDefault,
	}
}

func (s *Server) listETFs(w http.ResponseWriter, r *http.Request) {
	table, cs, err := s.etfData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "etfs", etfsPage{
		pageData: s.newPageData("/etfs"),
		Table:    table,
		Add:      etfForm{Exchange: defaultExchange, Categories: cs},
	})
}

// readETFForm reads and checks the ETF fields. The category must be one
// of cs.
func readETFForm(f *form, cs []domain.Category) domain.ETF {
	e := domain.ETF{
		Ticker:     strings.ToUpper(f.text("ticker", msgETFTicker)),
		Name:       f.text("name", msgETFName),
		Exchange:   strings.ToUpper(f.text("exchange", msgETFExchange)),
		CategoryID: f.id("category", msgETFCategory),
	}
	if e.CategoryID != 0 && !hasCategory(cs, e.CategoryID) {
		f.Fail("category", msgETFCategory)
	}
	return e
}

func hasCategory(cs []domain.Category, id int64) bool {
	for _, c := range cs {
		if c.ID == id {
			return true
		}
	}
	return false
}

// etfFormAgain returns the form with the values that the owner typed.
func etfFormAgain(f *form, id, categoryID int64, cs []domain.Category) etfForm {
	return etfForm{
		ID: id, Ticker: f.Get("ticker"), Name: f.Get("name"), Exchange: f.Get("exchange"),
		CategoryID: categoryID, Categories: cs, Errors: f.Errors,
	}
}

// createETF adds an ETF. Before the save, it checks the symbol with the
// price source and saves the prices that come back. On success, it
// returns the table and an empty add form. On a field error, it returns
// the add form with its messages.
func (s *Server) createETF(w http.ResponseWriter, r *http.Request) {
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	e := readETFForm(f, cs)

	var prices []domain.Price
	checked := false
	if f.Valid() {
		if err := s.checkNotDuplicate(r, f, e); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if f.Valid() {
		prices, checked = s.checkSymbol(r, f, e)
	}
	if f.Valid() {
		id, err := s.store.CreateETF(r.Context(), e)
		switch {
		case errors.Is(err, domain.ErrDuplicate):
			f.Fail("symbol", msgETFDuplicate)
		case err != nil:
			s.serverError(w, r, err)
			return
		case len(prices) > 0:
			// The ETF is saved. If this fails, the fetcher gets the
			// prices at its next run.
			if _, err := s.store.SavePrices(r.Context(), id, prices); err != nil {
				s.log.Warn("save prices of new ETF", "ticker", e.Ticker, "error", err)
			}
		}
	}
	if !f.Valid() {
		retarget(w, "#etf-add-form", "outerHTML")
		s.partial(w, r, "etfs", "etf-form", http.StatusUnprocessableEntity, etfFormAgain(f, 0, e.CategoryID, cs))
		return
	}

	table, cs, err := s.etfData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !checked {
		table.Notice = msgETFNotChecked
	}
	s.parts(w, r, "etfs", http.StatusOK,
		part{"etf-table", table},
		part{"etf-form", etfForm{Exchange: defaultExchange, Categories: cs, OOB: true}},
	)
}

// checkNotDuplicate fails the symbol (ticker and exchange) if another ETF
// has the same ticker and exchange. It runs before the symbol check, so a
// duplicate uses no EODHD call.
func (s *Server) checkNotDuplicate(r *http.Request, f *form, e domain.ETF) error {
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		return err
	}
	for _, other := range etfs {
		if other.ID != e.ID && other.Ticker == e.Ticker && other.Exchange == e.Exchange {
			f.Fail("symbol", msgETFDuplicate)
		}
	}
	return nil
}

// checkSymbol asks the price source for the recent prices of the symbol
// of e. It returns the prices, and false if price fetch is off and no
// check ran. If the source does not know the symbol or the check fails,
// it fails the symbol (ticker and exchange).
func (s *Server) checkSymbol(r *http.Request, f *form, e domain.ETF) ([]domain.Price, bool) {
	if s.priceCheck == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), priceCheckTimeout)
	defer cancel()

	prices, err := s.priceCheck(ctx, e.Ticker, e.Exchange)
	switch {
	case errors.Is(err, domain.ErrUnknownSymbol), err == nil && len(prices) == 0:
		f.Fail("symbol", fmt.Sprintf(msgETFUnknown, e.Ticker, e.Exchange))
	case err != nil:
		s.log.Warn("check symbol", "ticker", e.Ticker, "exchange", e.Exchange, "error", err)
		f.Fail("symbol", msgETFCheckFailed)
	}
	return prices, true
}

// etfRow returns one row as text. The Cancel button of an edit row uses
// it.
func (s *Server) etfRow(w http.ResponseWriter, r *http.Request) {
	e, ok := s.getETF(w, r)
	if !ok {
		return
	}
	c, err := s.store.GetCategory(r.Context(), e.CategoryID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	row := toETFRow(e, c.Name)
	row.CanRefetch = s.refetch != nil
	s.partial(w, r, "etfs", "etf-row", http.StatusOK, row)
}

// editETFRow returns one row as a form.
func (s *Server) editETFRow(w http.ResponseWriter, r *http.Request) {
	e, ok := s.getETF(w, r)
	if !ok {
		return
	}
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "etfs", "etf-edit-row", http.StatusOK, etfForm{
		ID: e.ID, Ticker: e.Ticker, Name: e.Name, Exchange: e.Exchange,
		CategoryID: e.CategoryID, Categories: cs,
	})
}

// getETF reads the ETF of the {id} path value. If it fails, it answers
// the request and returns false.
func (s *Server) getETF(w http.ResponseWriter, r *http.Request) (domain.ETF, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return domain.ETF{}, false
	}
	e, err := s.store.GetETF(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgETFGone)
		return e, false
	case err != nil:
		s.serverError(w, r, err)
		return e, false
	}
	return e, true
}

// updateETF saves an edit row. If the ticker or the exchange changes, it
// checks the new symbol first, and replaces the stored prices of the ETF
// with the prices of the new symbol. On success, it returns the table. On
// a field error, it returns only the edit row, retargeted to that row.
func (s *Server) updateETF(w http.ResponseWriter, r *http.Request) {
	old, ok := s.getETF(w, r)
	if !ok {
		return
	}
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	e := readETFForm(f, cs)
	e.ID = old.ID
	symbolChanged := e.Ticker != old.Ticker || e.Exchange != old.Exchange

	var prices []domain.Price
	checked := true
	if f.Valid() && symbolChanged {
		if err := s.checkNotDuplicate(r, f, e); err != nil {
			s.serverError(w, r, err)
			return
		}
		if f.Valid() {
			prices, checked = s.checkSymbol(r, f, e)
		}
	}
	if f.Valid() {
		err := s.store.UpdateETF(r.Context(), e)
		switch {
		case errors.Is(err, domain.ErrDuplicate):
			f.Fail("symbol", msgETFDuplicate)
		case errors.Is(err, domain.ErrNotFound):
			s.flash(w, http.StatusNotFound, msgETFGone)
			return
		case err != nil:
			s.serverError(w, r, err)
			return
		case symbolChanged:
			// The stored prices belong to the old symbol. With no new
			// prices, the fetcher fills them at its next run.
			if err := s.store.ReplacePrices(r.Context(), e.ID, prices); err != nil {
				s.log.Warn("replace prices after a symbol change", "ticker", e.Ticker, "error", err)
			}
		}
	}
	if !f.Valid() {
		retarget(w, fmt.Sprintf("#etf-%d", e.ID), "outerHTML")
		s.partial(w, r, "etfs", "etf-edit-row", http.StatusUnprocessableEntity, etfFormAgain(f, e.ID, e.CategoryID, cs))
		return
	}

	table, _, err := s.etfData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !checked {
		table.Notice = msgETFNotChecked
	}
	s.partial(w, r, "etfs", "etf-table", http.StatusOK, table)
}

// setDefaultETF makes an ETF the default of its category and returns the
// table, because the old default changes too.
func (s *Server) setDefaultETF(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.SetDefaultETF(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgETFGone)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	s.etfTable(w, r)
}

// etfTable answers with the table container only.
func (s *Server) etfTable(w http.ResponseWriter, r *http.Request) {
	table, _, err := s.etfData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "etfs", "etf-table", http.StatusOK, table)
}

// refetchETF gets all prices of one ETF from its first purchase, or from
// 30 days ago with no purchases, and replaces the stored prices with them.
// If the call fails or returns nothing, the stored prices stay. It answers
// with the table and a notice with the result.
func (s *Server) refetchETF(w http.ResponseWriter, r *http.Request) {
	e, ok := s.getETF(w, r)
	if !ok {
		return
	}
	if s.refetch == nil {
		s.flash(w, http.StatusConflict, msgRefetchOff)
		return
	}
	purchases, err := s.store.ListPurchases(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	from := s.today().AddDays(-refetchNewETFDays)
	for _, p := range purchases { // sorted by date, so the first match is the first purchase
		if p.ETFID == e.ID {
			from = p.Date
			break
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), priceCheckTimeout)
	defer cancel()
	prices, err := s.refetch(ctx, e.Ticker, e.Exchange, from)

	var notice string
	switch {
	case err != nil:
		s.log.Warn("refetch prices", "ticker", e.Ticker, "from", from.String(), "error", err)
		notice = fmt.Sprintf(msgRefetchFailed, e.Ticker)
	case len(prices) == 0:
		notice = fmt.Sprintf(msgRefetchEmpty, e.Ticker, e.Exchange)
	default:
		if err := s.store.ReplacePrices(r.Context(), e.ID, prices); err != nil {
			s.serverError(w, r, err)
			return
		}
		notice = fmt.Sprintf(msgRefetchSaved, len(prices), e.Ticker)
	}

	table, _, err := s.etfData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	table.Notice = notice
	s.partial(w, r, "etfs", "etf-table", http.StatusOK, table)
}
