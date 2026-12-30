package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

const (
	msgPurchaseFuture = "The date cannot be in the future."
	msgPurchaseETF    = "Select an ETF."
	msgPurchaseUnits  = "Enter a whole number of units greater than 0."
	msgPurchasePrice  = "Enter a price greater than 0."
	msgPurchaseFee    = "Enter a fee of 0 or more."
	msgPurchaseGone   = "This purchase no longer exists. Reload the page."
)

// purchasesPage is the data of the purchases page.
type purchasesPage struct {
	pageData
	Table purchaseTable
	Add   purchaseForm
}

// purchaseTable is the table container. Add, save and delete replace it.
type purchaseTable struct {
	Rows []purchaseRow
}

type purchaseRow struct {
	ID     int64
	Date   string
	Ticker string
	Units  int64
	Price  string // "€98.4567"
	Fee    string // "€1.50"
	Total  string // units × price + fee, "€986.07"
}

// purchaseForm is the add form (ID 0) or the edit form of one row. The
// fields hold text, so a form with errors shows what the owner typed.
type purchaseForm struct {
	ID     int64
	Date   string
	ETFID  int64
	Units  string
	Price  string
	Fee    string
	ETFs   []domain.ETF // the options of the select list
	Errors map[string]string
	OOB    bool
}

// editMoney is the text of a money value in an edit field. It keeps all 4
// decimals, so a save does not change the value, but removes trailing
// zeros after the second decimal: 1.5 shows as "1.50", 1.2345 as "1.2345".
func editMoney(m value.Money) string {
	s := m.Format(4)
	for strings.HasSuffix(s, "0") && len(s)-strings.IndexByte(s, '.') > 3 {
		s = s[:len(s)-1]
	}
	return s
}

func toPurchaseRow(p domain.Purchase, ticker string) purchaseRow {
	return purchaseRow{
		ID:     p.ID,
		Date:   p.Date.String(),
		Ticker: ticker,
		Units:  p.Units,
		Price:  formatPrice(p.Price),
		Fee:    formatAmount(p.Fee),
		Total:  formatAmount(p.Price.Times(p.Units) + p.Fee),
	}
}

// today returns the current date in the time zone of the app.
func (s *Server) today() value.Date {
	return value.DateOf(time.Now().In(s.loc))
}

// purchaseData reads the purchases and the ETFs. It returns the table,
// newest first, and the ETFs for the select lists.
func (s *Server) purchaseData(r *http.Request) (purchaseTable, []domain.ETF, error) {
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		return purchaseTable{}, nil, err
	}
	purchases, err := s.store.ListPurchases(r.Context())
	if err != nil {
		return purchaseTable{}, nil, err
	}
	tickers := make(map[int64]string, len(etfs))
	for _, e := range etfs {
		tickers[e.ID] = e.Ticker
	}
	// The store returns the oldest first, as the fetcher needs.
	table := purchaseTable{Rows: make([]purchaseRow, 0, len(purchases))}
	for i := len(purchases) - 1; i >= 0; i-- {
		p := purchases[i]
		table.Rows = append(table.Rows, toPurchaseRow(p, tickers[p.ETFID]))
	}
	return table, etfs, nil
}

func (s *Server) emptyPurchaseForm(etfs []domain.ETF, oob bool) purchaseForm {
	return purchaseForm{Date: s.today().String(), Fee: "0", ETFs: etfs, OOB: oob}
}

func (s *Server) listPurchases(w http.ResponseWriter, r *http.Request) {
	table, etfs, err := s.purchaseData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "purchases", purchasesPage{
		pageData: s.newPageData("/purchases"),
		Table:    table,
		Add:      s.emptyPurchaseForm(etfs, false),
	})
}

// readPurchaseForm reads and checks the purchase fields. The ETF must be
// one of etfs.
func (s *Server) readPurchaseForm(f *form, etfs []domain.ETF) domain.Purchase {
	p := domain.Purchase{
		Date:  f.date("date"),
		ETFID: f.id("etf", msgPurchaseETF),
		Units: f.wholeNumber("units"),
		Price: f.money("price"),
		Fee:   f.money("fee"),
	}
	if _, bad := f.Errors["date"]; !bad && p.Date.After(s.today()) {
		f.Fail("date", msgPurchaseFuture)
	}
	if p.ETFID != 0 && !hasETF(etfs, p.ETFID) {
		f.Fail("etf", msgPurchaseETF)
	}
	if _, bad := f.Errors["units"]; !bad && p.Units <= 0 {
		f.Fail("units", msgPurchaseUnits)
	}
	if _, bad := f.Errors["price"]; !bad && p.Price <= 0 {
		f.Fail("price", msgPurchasePrice)
	}
	if _, bad := f.Errors["fee"]; !bad && p.Fee < 0 {
		f.Fail("fee", msgPurchaseFee)
	}
	return p
}

func hasETF(etfs []domain.ETF, id int64) bool {
	for _, e := range etfs {
		if e.ID == id {
			return true
		}
	}
	return false
}

// purchaseFormAgain returns the form with the values that the owner typed.
func purchaseFormAgain(f *form, id, etfID int64, etfs []domain.ETF) purchaseForm {
	return purchaseForm{
		ID: id, Date: f.Get("date"), ETFID: etfID,
		Units: f.Get("units"), Price: f.Get("price"), Fee: f.Get("fee"),
		ETFs: etfs, Errors: f.Errors,
	}
}

// createPurchase adds a purchase. On success, it returns the table and an
// empty add form. On a field error, it returns the add form with its
// messages.
func (s *Server) createPurchase(w http.ResponseWriter, r *http.Request) {
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p := s.readPurchaseForm(f, etfs)

	if !f.Valid() {
		retarget(w, "#purchase-add-form", "outerHTML")
		s.partial(w, r, "purchases", "purchase-form", http.StatusUnprocessableEntity, purchaseFormAgain(f, 0, p.ETFID, etfs))
		return
	}
	if _, err := s.store.CreatePurchase(r.Context(), p); err != nil {
		s.serverError(w, r, err)
		return
	}

	table, etfs, err := s.purchaseData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.parts(w, r, "purchases", http.StatusOK,
		part{"purchase-table", table},
		part{"purchase-form", s.emptyPurchaseForm(etfs, true)},
	)
}

// purchaseRow returns one row as text. The Cancel button of an edit row
// uses it.
func (s *Server) purchaseRow(w http.ResponseWriter, r *http.Request) {
	p, ok := s.getPurchase(w, r)
	if !ok {
		return
	}
	e, err := s.store.GetETF(r.Context(), p.ETFID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "purchases", "purchase-row", http.StatusOK, toPurchaseRow(p, e.Ticker))
}

// editPurchaseRow returns one row as a form.
func (s *Server) editPurchaseRow(w http.ResponseWriter, r *http.Request) {
	p, ok := s.getPurchase(w, r)
	if !ok {
		return
	}
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "purchases", "purchase-edit-row", http.StatusOK, purchaseForm{
		ID: p.ID, Date: p.Date.String(), ETFID: p.ETFID,
		Units: fmt.Sprint(p.Units), Price: editMoney(p.Price), Fee: editMoney(p.Fee),
		ETFs: etfs,
	})
}

// getPurchase reads the purchase of the {id} path value. If it fails, it
// answers the request and returns false.
func (s *Server) getPurchase(w http.ResponseWriter, r *http.Request) (domain.Purchase, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return domain.Purchase{}, false
	}
	p, err := s.store.GetPurchase(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgPurchaseGone)
		return p, false
	case err != nil:
		s.serverError(w, r, err)
		return p, false
	}
	return p, true
}

// updatePurchase saves an edit row. On success, it returns the table. On
// a field error, it returns only the edit row, retargeted to that row.
func (s *Server) updatePurchase(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	etfs, err := s.store.ListETFs(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p := s.readPurchaseForm(f, etfs)
	p.ID = id

	if !f.Valid() {
		retarget(w, fmt.Sprintf("#purchase-%d", id), "outerHTML")
		s.partial(w, r, "purchases", "purchase-edit-row", http.StatusUnprocessableEntity, purchaseFormAgain(f, id, p.ETFID, etfs))
		return
	}
	err = s.store.UpdatePurchase(r.Context(), p)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgPurchaseGone)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	s.purchaseTable(w, r)
}

// deletePurchase removes a purchase and returns the table.
func (s *Server) deletePurchase(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeletePurchase(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgPurchaseGone)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	s.purchaseTable(w, r)
}

// purchaseTable answers with the table container only.
func (s *Server) purchaseTable(w http.ResponseWriter, r *http.Request) {
	table, _, err := s.purchaseData(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.partial(w, r, "purchases", "purchase-table", http.StatusOK, table)
}
