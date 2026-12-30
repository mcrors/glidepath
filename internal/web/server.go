// Package web serves the Glidepath pages over HTTP.
package web

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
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
	ListETFs(ctx context.Context) ([]domain.ETF, error)
	LatestPrices(ctx context.Context) (map[int64]domain.Price, error)
}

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
}

// Server holds the parsed templates and the dependencies of the handlers.
type Server struct {
	store       Store
	log         *slog.Logger
	version     string
	loc         *time.Location
	fetchStatus func() FetchStatus
	pages       map[string]*template.Template
}

// New parses the templates and returns the HTTP handler of the app.
func New(opts Options) (http.Handler, error) {
	pages, err := parsePages("dashboard")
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
		pages:       pages,
	}
	return s.logRequests(s.routes()), nil
}

func (s *Server) routes() http.Handler {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the embed pattern guarantees the folder
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.dashboard)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	return mux
}

// parsePages parses the layout together with each page template. Each
// page gets its own template set, because every page defines the same
// "title" and "content" blocks.
func parsePages(names ...string) (map[string]*template.Template, error) {
	pages := make(map[string]*template.Template, len(names))
	for _, name := range names {
		t, err := template.ParseFS(templateFiles, "templates/layout.html", "templates/"+name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse page %s: %w", name, err)
		}
		pages[name] = t
	}
	return pages, nil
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
		{Label: "Spread", Path: "/spread"},
		{Label: "Purchases", Path: "/purchases"},
		{Label: "ETFs", Path: "/etfs"},
		{Label: "Categories", Path: "/categories"},
	}
	for i := range nav {
		nav[i].Active = nav[i].Path == activePath
	}
	return pageData{Nav: nav, Version: s.version}
}

// render writes a full page. A template error after the first byte
// cannot change the status, so render executes into memory first.
func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data any) {
	t, ok := s.pages[page]
	if !ok {
		s.serverError(w, r, fmt.Errorf("no page %q", page))
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		s.serverError(w, r, fmt.Errorf("render %s: %w", page, err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	http.Error(w, "Something went wrong. Check the log for details.", http.StatusInternalServerError)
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
