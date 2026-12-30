package store

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/mcrors/glidepath/internal/domain"
)

func TestCategoryCRUD(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	bonds, err := s.CreateCategory(ctx, "Bonds", 2500)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := s.CreateCategory(ctx, "Whole market", 6000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCategory(ctx, "Bonds", 100); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate name: error = %v, want ErrDuplicate", err)
	}

	got, err := s.GetCategory(ctx, bonds)
	if err != nil || got != (domain.Category{ID: bonds, Name: "Bonds", TargetBP: 2500}) {
		t.Errorf("GetCategory = %+v, %v", got, err)
	}

	if err := s.UpdateCategory(ctx, domain.Category{ID: bonds, Name: "Bond funds", TargetBP: 2400}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateCategory(ctx, domain.Category{ID: bonds, Name: "Whole market", TargetBP: 2400}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("rename to an existing name: error = %v, want ErrDuplicate", err)
	}

	list, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Category{
		{ID: bonds, Name: "Bond funds", TargetBP: 2400},
		{ID: whole, Name: "Whole market", TargetBP: 6000},
	}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("ListCategories = %+v, want %+v", list, want)
	}

	if err := s.DeleteCategory(ctx, bonds); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetCategory(ctx, bonds); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetCategory after delete: error = %v, want ErrNotFound", err)
	}
}

func TestCategoryNotFound(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	if _, err := s.GetCategory(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetCategory: error = %v, want ErrNotFound", err)
	}
	if err := s.UpdateCategory(ctx, domain.Category{ID: 99, Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateCategory: error = %v, want ErrNotFound", err)
	}
	if err := s.DeleteCategory(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteCategory: error = %v, want ErrNotFound", err)
	}
}

func TestDeleteCategoryThatHoldsAnETF(t *testing.T) {
	s := openTemp(t)
	seed(t, s) // category 1 holds ETF 1

	if err := s.DeleteCategory(context.Background(), 1); !errors.Is(err, ErrInUse) {
		t.Errorf("error = %v, want ErrInUse", err)
	}
}
