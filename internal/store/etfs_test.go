package store

import (
	"context"
	"errors"
	"testing"

	"github.com/mcrors/glidepath/internal/domain"
)

// defaults returns the IDs of the default ETFs of a category.
func defaults(t *testing.T, s *Store, categoryID int64) []int64 {
	t.Helper()
	etfs, err := s.ListETFs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, e := range etfs {
		if e.CategoryID == categoryID && e.IsDefault {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

func twoCategories(t *testing.T, s *Store) (whole, bonds int64) {
	t.Helper()
	ctx := context.Background()
	whole, err := s.CreateCategory(ctx, "Whole market", 7500)
	if err != nil {
		t.Fatal(err)
	}
	bonds, err = s.CreateCategory(ctx, "Bonds", 2500)
	if err != nil {
		t.Fatal(err)
	}
	return whole, bonds
}

func TestCreateETFFirstIsDefault(t *testing.T) {
	s := openTemp(t)
	whole, _ := twoCategories(t, s)
	ctx := context.Background()

	vwce, err := s.CreateETF(ctx, domain.ETF{Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: whole})
	if err != nil {
		t.Fatal(err)
	}
	// IsDefault in the input is ignored.
	if _, err := s.CreateETF(ctx, domain.ETF{Ticker: "IWDA", Name: "MSCI World", Exchange: "XETRA", CategoryID: whole, IsDefault: true}); err != nil {
		t.Fatal(err)
	}
	if got := defaults(t, s, whole); len(got) != 1 || got[0] != vwce {
		t.Errorf("defaults = %v, want only VWCE (%d)", got, vwce)
	}

	got, err := s.GetETF(ctx, vwce)
	if err != nil || got != (domain.ETF{ID: vwce, Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: whole, IsDefault: true}) {
		t.Errorf("GetETF = %+v, %v", got, err)
	}
}

func TestCreateETFDuplicate(t *testing.T) {
	s := openTemp(t)
	whole, _ := twoCategories(t, s)
	ctx := context.Background()
	e := domain.ETF{Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: whole}
	if _, err := s.CreateETF(ctx, e); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateETF(ctx, e); !errors.Is(err, ErrDuplicate) {
		t.Errorf("error = %v, want ErrDuplicate", err)
	}
}

func TestSetDefaultETF(t *testing.T) {
	s := openTemp(t)
	whole, _ := twoCategories(t, s)
	ctx := context.Background()
	s.CreateETF(ctx, domain.ETF{Ticker: "VWCE", Name: "All-World", Exchange: "XETRA", CategoryID: whole}) // the default
	iwda, _ := s.CreateETF(ctx, domain.ETF{Ticker: "IWDA", Name: "World", Exchange: "XETRA", CategoryID: whole})

	if err := s.SetDefaultETF(ctx, iwda); err != nil {
		t.Fatal(err)
	}
	if got := defaults(t, s, whole); len(got) != 1 || got[0] != iwda {
		t.Errorf("defaults = %v, want only IWDA (%d)", got, iwda)
	}
	// Setting the current default again changes nothing.
	if err := s.SetDefaultETF(ctx, iwda); err != nil {
		t.Fatal(err)
	}
	if got := defaults(t, s, whole); len(got) != 1 || got[0] != iwda {
		t.Errorf("defaults = %v, want only IWDA", got)
	}

	if err := s.SetDefaultETF(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown ETF: error = %v, want ErrNotFound", err)
	}
}

func TestUpdateETF(t *testing.T) {
	s := openTemp(t)
	whole, bonds := twoCategories(t, s)
	ctx := context.Background()
	vwce, _ := s.CreateETF(ctx, domain.ETF{Ticker: "VWCE", Name: "All-World", Exchange: "XETRA", CategoryID: whole})
	iwda, _ := s.CreateETF(ctx, domain.ETF{Ticker: "IWDA", Name: "World", Exchange: "XETRA", CategoryID: whole})

	// A change in the same category keeps the default flag.
	if err := s.UpdateETF(ctx, domain.ETF{ID: vwce, Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: whole}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetETF(ctx, vwce); !got.IsDefault || got.Name != "FTSE All-World" {
		t.Errorf("after rename: %+v, want the default with the new name", got)
	}

	// A move of the default to another category clears the flag. The old
	// category then has no default.
	if err := s.UpdateETF(ctx, domain.ETF{ID: vwce, Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: bonds}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetETF(ctx, vwce); got.IsDefault || got.CategoryID != bonds {
		t.Errorf("after move: %+v, want category %d and no default", got, bonds)
	}
	if got := defaults(t, s, whole); len(got) != 0 {
		t.Errorf("old category defaults = %v, want none", got)
	}

	if err := s.UpdateETF(ctx, domain.ETF{ID: iwda, Ticker: "VWCE", Name: "x", Exchange: "XETRA", CategoryID: whole}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate ticker: error = %v, want ErrDuplicate", err)
	}
	if err := s.UpdateETF(ctx, domain.ETF{ID: 99, Ticker: "X", Name: "x", Exchange: "XETRA", CategoryID: whole}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown ETF: error = %v, want ErrNotFound", err)
	}
	if _, err := s.GetETF(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetETF unknown: error = %v, want ErrNotFound", err)
	}
}
