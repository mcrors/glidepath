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
)

//go:embed templates/*.html
var templateFiles embed.FS

// The explicit patterns make the build fail if app.css is missing. Run
// make css first.
//
//go:embed static/*.css static/*.js
var staticFiles embed.FS

// Pinger checks that the database answers. *store.Store implements it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options holds what the server needs from main.
type Options struct {
	DB      Pinger
	Logger  *slog.Logger
	Version string
}

// Server holds the parsed templates and the dependencies of the handlers.
type Server struct {
	db      Pinger
	log     *slog.Logger
	version string
	pages   map[string]*template.Template
}

// New parses the templates and returns the HTTP handler of the app.
func New(opts Options) (http.Handler, error) {
	pages, err := parsePages("dashboard")
	if err != nil {
		return nil, err
	}
	s := &Server{
		db:      opts.DB,
		log:     opts.Logger,
		version: opts.Version,
		pages:   pages,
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

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "dashboard", s.newPageData("/"))
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := s.db.Ping(ctx); err != nil {
		s.log.Warn("health check failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintln(w, "unavailable")
		return
	}
	fmt.Fprintln(w, "ok")
}
