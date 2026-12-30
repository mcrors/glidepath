package web

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
)

const (
	layoutFile   = "templates/layout.html"
	partialsFile = "templates/partials.html" // partials that every page can use
)

// parseTemplates parses one template set for each page: the layout, the
// shared partials and the page. Each page gets its own set, because every
// page defines the same "title" and "content" blocks. It also returns the
// shared partials alone, for responses that belong to no page.
func parseTemplates(pageNames ...string) (map[string]*template.Template, *template.Template, error) {
	pages := make(map[string]*template.Template, len(pageNames))
	for _, name := range pageNames {
		t, err := template.ParseFS(templateFiles, layoutFile, partialsFile, "templates/"+name+".html")
		if err != nil {
			return nil, nil, fmt.Errorf("parse page %s: %w", name, err)
		}
		pages[name] = t
	}
	shared, err := template.ParseFS(templateFiles, partialsFile)
	if err != nil {
		return nil, nil, fmt.Errorf("parse partials: %w", err)
	}
	return pages, shared, nil
}

// isHTMX reports whether htmx sent the request.
func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// page writes the full page for a normal request, or only the named
// partial of the page for an htmx request.
func (s *Server) page(w http.ResponseWriter, r *http.Request, page, partial string, data any) {
	if isHTMX(r) {
		s.partial(w, r, page, partial, http.StatusOK, data)
		return
	}
	s.render(w, r, page, data)
}

// render writes a full page.
func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data any) {
	s.execute(w, r, page, "layout", http.StatusOK, data)
}

// partial writes one named template of a page with the given status.
func (s *Server) partial(w http.ResponseWriter, r *http.Request, page, name string, status int, data any) {
	s.execute(w, r, page, name, status, data)
}

// execute runs a template into memory first, because a template error
// after the first byte can no longer change the status.
func (s *Server) execute(w http.ResponseWriter, r *http.Request, page, name string, status int, data any) {
	t, ok := s.pages[page]
	if !ok {
		s.serverError(w, r, fmt.Errorf("no page %q", page))
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		s.serverError(w, r, fmt.Errorf("render %s/%s: %w", page, name, err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

const serverErrorText = "Something went wrong. Check the log for details."

// serverError logs err and answers 500. For an htmx request, the answer
// is an error banner that replaces the #flash area, and the part of the
// page that sent the request stays as it was.
func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)

	if !isHTMX(r) {
		http.Error(w, serverErrorText, http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := s.shared.ExecuteTemplate(&buf, "flash", serverErrorText); err != nil {
		s.log.Error("render flash", "error", err)
		http.Error(w, serverErrorText, http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Retarget", "#flash")
	w.Header().Set("HX-Reswap", "innerHTML")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	buf.WriteTo(w)
}
