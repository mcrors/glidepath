package store

import (
	"context"
	"errors"
	"testing"

	"github.com/mcrors/glidepath/internal/domain"
)

func TestPurchaseCRUD(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()

	p := domain.Purchase{ETFID: 1, Date: date(t, "2026-03-02"), Units: 10, Price: money(t, "98.4567"), Fee: money(t, "1.50")}
	id, err := s.CreatePurchase(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = id

	got, err := s.GetPurchase(ctx, id)
	if err != nil || got != p {
		t.Errorf("GetPurchase = %+v, %v; want %+v", got, err, p)
	}

	p.ETFID, p.Date, p.Units, p.Price, p.Fee = 2, date(t, "2026-03-03"), 7, money(t, "100"), 0
	if err := s.UpdatePurchase(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetPurchase(ctx, id); got != p {
		t.Errorf("after update = %+v, want %+v", got, p)
	}

	if err := s.DeletePurchase(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPurchase(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetPurchase after delete: error = %v, want ErrNotFound", err)
	}
}

func TestPurchaseNotFound(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()
	p := domain.Purchase{ID: 99, ETFID: 1, Date: date(t, "2026-03-02"), Units: 1, Price: 1}

	if _, err := s.GetPurchase(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetPurchase: error = %v, want ErrNotFound", err)
	}
	if err := s.UpdatePurchase(ctx, p); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdatePurchase: error = %v, want ErrNotFound", err)
	}
	if err := s.DeletePurchase(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeletePurchase: error = %v, want ErrNotFound", err)
	}
}

func TestPurchaseKeepsETF(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()
	if _, err := s.CreatePurchase(ctx, domain.Purchase{ETFID: 1, Date: date(t, "2026-03-02"), Units: 1, Price: 1}); err != nil {
		t.Fatal(err)
	}
	// ON DELETE RESTRICT: an ETF with purchases cannot be deleted.
	if err := exec(t, s, "DELETE FROM etfs WHERE id = 1"); !errors.Is(err, ErrInUse) {
		t.Errorf("delete of an ETF with purchases: error = %v, want ErrInUse", err)
	}
}
