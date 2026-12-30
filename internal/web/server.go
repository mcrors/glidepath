// Package web serves the Glidepath pages over HTTP.
package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

//go:embed templates/*.html
var templateFiles embed.FS

// The explicit patterns make the build fail if app.css is missing. Run
// make css first.
//
//go:embed static/*.css static/*.js
var staticFiles embed.FS

// Store is what the handlers read. *store.Store implements it.
type Store interface {
	Ping(ctx context.Context) error

	ListCategories(ctx context.Context) ([]domain.Category, error)
	GetCategory(ctx context.Context, id int64) (domain.Category, error)
	CreateCategory(ctx context.Context, name string, targetBP int64) (int64, error)
	UpdateCategory(ctx context.Context, c domain.Category) error
	DeleteCategory(ctx context.Context, id int64) error

	ListETFs(ctx context.Context) ([]domain.ETF, error)
	GetETF(ctx context.Context, id int64) (domain.ETF, error)
	CreateETF(ctx context.Context, e domain.ETF) (int64, error)
	UpdateETF(ctx context.Context, e domain.ETF) error
	SetDefaultETF(ctx context.Context, id int64) error

	ListPurchases(ctx context.Context) ([]domain.Purchase, error)
	GetPurchase(ctx context.Context, id int64) (domain.Purchase, error)
	CreatePurchase(ctx context.Context, p domain.Purchase) (int64, error)
	UpdatePurchase(ctx context.Context, p domain.Purchase) error
	DeletePurchase(ctx context.Context, id int64) error

	LatestPrices(ctx context.Context) (map[int64]domain.Price, error)
	SavePrices(ctx context.Context, etfID int64, prices []domain.Price) (int, error)
	ReplacePrices(ctx context.Context, etfID int64, prices []domain.Price) error
}

// PriceRefetch gets all closing prices of a symbol from the price source,
// from from up to the latest close that can exist.
type PriceRefetch func(ctx context.Context, ticker, exchange string, from value.Date) ([]domain.Price, error)

// PriceCheck gets the recent prices of a symbol from the price source.
// It returns domain.ErrUnknownSymbol if the source does not know the
// symbol.
type PriceCheck func(ctx context.Context, ticker, exchange string) ([]domain.Price, error)

// FetchStatus is the result of the last price fetch run.
type FetchStatus struct {
	LastRun  time.Time // zero before the first run
	Failures []FetchFailure
}

// FetchFailure is one ETF that failed in the last run.
type FetchFailure struct {
	Ticker string
	Err    string
}

// Options holds what the server needs from main.
type Options struct {
	Store    Store
	Logger   *slog.Logger
	Version  string
	Location *time.Location // the time zone for times on the pages
	// FetchStatus returns the status of the price fetcher. It is nil when
	// price fetch is off, because the app has no EODHD API key.
	FetchStatus func() FetchStatus
	// PriceCheck checks the symbol of a new or changed ETF. It is nil when
	// price fetch is off.
	PriceCheck PriceCheck
	// PriceRefetch refetches the prices of one ETF. It is nil when price
	// fetch is off.
	PriceRefetch PriceRefetch
}

// Server holds the parsed templates and the dependencies of the handlers.
type Server struct {
	store       Store
	log         *slog.Logger
	version     string
	loc         *time.Location
	fetchStatus func() FetchStatus
	priceCheck  PriceCheck
	refetch     PriceRefetch
	pages       map[string]*template.Template // layout, shared partials and one page
	shared      *template.Template            // shared partials only, such as "flash"
}

// New parses the templates and returns the HTTP handler of the app.
func New(opts Options) (http.Handler, error) {
	pages, shared, err := parseTemplates("dashboard", "categories", "etfs", "purchases", "spread")
	if err != nil {
		return nil, err
	}
	loc := opts.Location
	if loc == nil {
		loc = time.UTC
	}
	s := &Server{
		store:       opts.Store,
		log:         opts.Logger,
		version:     opts.Version,
		loc:         loc,
		fetchStatus: opts.FetchStatus,
		priceCheck:  opts.PriceCheck,
		refetch:     opts.PriceRefetch,
		pages:       pages,
		shared:      shared,
	}
	// CrossOriginProtection rejects a POST, PUT or DELETE that a page on
	// another site sends from the browser. The app has no login, so this
	// is what stops another page from changing the data.
	csrf := http.NewCrossOriginProtection()
	return s.logRequests(csrf.Handler(s.routes())), nil
}

func (s *Server) routes() http.Handler {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the embed pattern guarantees the folder
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.dashboard)
	mux.HandleFunc("GET /spread", s.spreadPage)
	mux.HandleFunc("GET /spread/result", s.spreadResult)
	mux.HandleFunc("GET /categories", s.listCategories)
	mux.HandleFunc("POST /categories", s.createCategory)
	mux.HandleFunc("GET /categories/{id}", s.categoryRow)
	mux.HandleFunc("GET /categories/{id}/edit", s.editCategoryRow)
	mux.HandleFunc("PUT /categories/{id}", s.updateCategory)
	mux.HandleFunc("DELETE /categories/{id}", s.deleteCategory)
	mux.HandleFunc("GET /etfs", s.listETFs)
	mux.HandleFunc("POST /etfs", s.createETF)
	mux.HandleFunc("GET /etfs/{id}", s.etfRow)
	mux.HandleFunc("GET /etfs/{id}/edit", s.editETFRow)
	mux.HandleFunc("PUT /etfs/{id}", s.updateETF)
	mux.HandleFunc("POST /etfs/{id}/default", s.setDefaultETF)
	mux.HandleFunc("POST /etfs/{id}/refetch", s.refetchETF)
	mux.HandleFunc("GET /purchases", s.listPurchases)
	mux.HandleFunc("POST /purchases", s.createPurchase)
	mux.HandleFunc("GET /purchases/{id}", s.purchaseRow)
	mux.HandleFunc("GET /purchases/{id}/edit", s.editPurchaseRow)
	mux.HandleFunc("PUT /purchases/{id}", s.updatePurchase)
	mux.HandleFunc("DELETE /purchases/{id}", s.deletePurchase)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	return mux
}

// navItem is one link in the nav bar.
type navItem struct {
	Label  string
	Path   string
	Ready  bool // false until the page exists
	Active bool
}

// pageData is the data that every page template receives.
type pageData struct {
	Nav     []navItem
	Version string
}

func (s *Server) newPageData(activePath string) pageData {
	nav := []navItem{
		{Label: "Dashboard", Path: "/", Ready: true},
		{Label: "Spread", Path: "/spread", Ready: true},
		{Label: "Purchases", Path: "/purchases", Ready: true},
		{Label: "ETFs", Path: "/etfs", Ready: true},
		{Label: "Categories", Path: "/categories", Ready: true},
	}
	for i := range nav {
		nav[i].Active = nav[i].Path == activePath
	}
	return pageData{Nav: nav, Version: s.version}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("health check failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintln(w, "unavailable")
		return
	}
	fmt.Fprintln(w, "ok")
}
