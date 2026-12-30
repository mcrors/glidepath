package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/mcrors/glidepath/internal/domain"
)

const (
	msgCategoryName      = "Enter a name."
	msgCategoryDuplicate = "A category with this name already exists."
	msgCategoryInUse     = "This category still holds ETFs. Move them to another category first."
	msgCategoryGone      = "This category no longer exists. Reload the page."
)

// categoriesPage is the data of the categories page.
type categoriesPage struct {
	pageData
	Rows   []categoryRow
	Banner targetBanner
	Add    categoryForm
}

type categoryRow struct {
	ID     int64
	Name   string
	Target string // "60.00"
}

// categoryForm is the add form (ID 0) or the edit form of one row.
type categoryForm struct {
	ID     int64
	Name   string
	Target string
	Errors map[string]string
	OOB    bool // send as an out-of-band swap
}

// targetBanner warns when the targets do not total 100%.
type targetBanner struct {
	Show  bool
	Total string // "95.00"
	OOB   bool
}

// formatBP shows basis points as a percentage with 2 decimals: 6000 is
// "60.00".
func formatBP(bp int64) string {
	return fmt.Sprintf("%d.%02d", bp/100, bp%100)
}

func toCategoryRow(c domain.Category) categoryRow {
	return categoryRow{ID: c.ID, Name: c.Name, Target: formatBP(c.TargetBP)}
}

func toCategoryRows(cs []domain.Category) []categoryRow {
	rows := make([]categoryRow, 0, len(cs))
	for _, c := range cs {
		rows = append(rows, toCategoryRow(c))
	}
	return rows
}

// newTargetBanner shows the warning when categories exist and their
// targets do not total 100%.
func newTargetBanner(cs []domain.Category, oob bool) targetBanner {
	total := domain.TargetTotalBP(cs)
	return targetBanner{
		Show:  len(cs) > 0 && total != 10000,
		Total: formatBP(total),
		OOB:   oob,
	}
}

// pathID reads the {id} path value. It answers 404 if the value is not a
// positive number.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "categories", categoriesPage{
		pageData: s.newPageData("/categories"),
		Rows:     toCategoryRows(cs),
		Banner:   newTargetBanner(cs, false),
	})
}

// createCategory adds a category. On success, it returns the table, the
// banner and an empty add form. On a field error, it returns the add
// form with its messages.
func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	name := f.text("name", msgCategoryName)
	targetBP := f.percent("target")

	if f.Valid() {
		_, err := s.store.CreateCategory(r.Context(), name, targetBP)
		switch {
		case errors.Is(err, domain.ErrDuplicate):
			f.Fail("name", msgCategoryDuplicate)
		case err != nil:
			s.serverError(w, r, err)
			return
		}
	}
	if !f.Valid() {
		retarget(w, "#category-add-form", "outerHTML")
		s.partial(w, r, "categories", "category-form", http.StatusUnprocessableEntity, categoryForm{
			Name: f.Get("name"), Target: f.Get("target"), Errors: f.Errors,
		})
		return
	}

	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.parts(w, r, "categories", http.StatusOK,
		part{"category-table", toCategoryRows(cs)},
		part{"target-banner", newTargetBanner(cs, true)},
		part{"category-form", categoryForm{OOB: true}},
	)
}

// categoryRow returns one row as text. The Cancel button of an edit row
// uses it.
func (s *Server) categoryRow(w http.ResponseWriter, r *http.Request) {
	c, ok := s.getCategory(w, r)
	if !ok {
		return
	}
	s.partial(w, r, "categories", "category-row", http.StatusOK, toCategoryRow(c))
}

// editCategoryRow returns one row as a form.
func (s *Server) editCategoryRow(w http.ResponseWriter, r *http.Request) {
	c, ok := s.getCategory(w, r)
	if !ok {
		return
	}
	s.partial(w, r, "categories", "category-edit-row", http.StatusOK, categoryForm{
		ID: c.ID, Name: c.Name, Target: formatBP(c.TargetBP),
	})
}

// getCategory reads the category of the {id} path value. If it fails, it
// answers the request and returns false.
func (s *Server) getCategory(w http.ResponseWriter, r *http.Request) (domain.Category, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return domain.Category{}, false
	}
	c, err := s.store.GetCategory(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgCategoryGone)
		return c, false
	case err != nil:
		s.serverError(w, r, err)
		return c, false
	}
	return c, true
}

// updateCategory saves an edit row. On success, it returns the table and
// the banner. On a field error, it returns only the edit row with its
// messages, retargeted to that row.
func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := parseForm(r)
	if err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	c := domain.Category{ID: id, Name: f.text("name", msgCategoryName), TargetBP: f.percent("target")}

	if f.Valid() {
		err := s.store.UpdateCategory(r.Context(), c)
		switch {
		case errors.Is(err, domain.ErrDuplicate):
			f.Fail("name", msgCategoryDuplicate)
		case errors.Is(err, domain.ErrNotFound):
			s.flash(w, http.StatusNotFound, msgCategoryGone)
			return
		case err != nil:
			s.serverError(w, r, err)
			return
		}
	}
	if !f.Valid() {
		retarget(w, fmt.Sprintf("#category-%d", id), "outerHTML")
		s.partial(w, r, "categories", "category-edit-row", http.StatusUnprocessableEntity, categoryForm{
			ID: id, Name: f.Get("name"), Target: f.Get("target"), Errors: f.Errors,
		})
		return
	}

	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.parts(w, r, "categories", http.StatusOK,
		part{"category-table", toCategoryRows(cs)},
		part{"target-banner", newTargetBanner(cs, true)},
	)
}

// deleteCategory removes a category. On success, it returns the table and
// the banner.
func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteCategory(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrInUse):
		s.flash(w, http.StatusConflict, msgCategoryInUse)
		return
	case errors.Is(err, domain.ErrNotFound):
		s.flash(w, http.StatusNotFound, msgCategoryGone)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}

	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.parts(w, r, "categories", http.StatusOK,
		part{"category-table", toCategoryRows(cs)},
		part{"target-banner", newTargetBanner(cs, true)},
	)
}
