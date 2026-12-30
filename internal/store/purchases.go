package store

import (
	"context"
	"fmt"

	"github.com/mcrors/glidepath/internal/domain"
)

// ListPurchases returns all purchases, sorted by date, then by ID.
func (s *Store) ListPurchases(ctx context.Context) ([]domain.Purchase, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, etf_id, date, units, price, fee
		FROM purchases
		ORDER BY date, id`)
	if err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}
	defer rows.Close()

	var purchases []domain.Purchase
	for rows.Next() {
		var p domain.Purchase
		if err := rows.Scan(&p.ID, &p.ETFID, &p.Date, &p.Units, &p.Price, &p.Fee); err != nil {
			return nil, fmt.Errorf("list purchases: %w", err)
		}
		purchases = append(purchases, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}
	return purchases, nil
}

// GetPurchase returns one purchase. ErrNotFound if no row has the ID.
func (s *Store) GetPurchase(ctx context.Context, id int64) (domain.Purchase, error) {
	var p domain.Purchase
	err := s.db.QueryRowContext(ctx, `
		SELECT id, etf_id, date, units, price, fee
		FROM purchases WHERE id = ?`, id,
	).Scan(&p.ID, &p.ETFID, &p.Date, &p.Units, &p.Price, &p.Fee)
	if err != nil {
		return p, fmt.Errorf("get purchase %d: %w", id, mapError(err))
	}
	return p, nil
}

// CreatePurchase adds a purchase and returns its ID.
func (s *Store) CreatePurchase(ctx context.Context, p domain.Purchase) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO purchases (etf_id, date, units, price, fee)
		VALUES (?, ?, ?, ?, ?)`,
		p.ETFID, p.Date, p.Units, p.Price, p.Fee)
	if err != nil {
		return 0, fmt.Errorf("create purchase: %w", mapError(err))
	}
	return res.LastInsertId()
}

// UpdatePurchase changes all fields of a purchase. ErrNotFound if no row
// has the ID.
func (s *Store) UpdatePurchase(ctx context.Context, p domain.Purchase) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE purchases
		SET etf_id = ?, date = ?, units = ?, price = ?, fee = ?
		WHERE id = ?`,
		p.ETFID, p.Date, p.Units, p.Price, p.Fee, p.ID)
	if err != nil {
		return fmt.Errorf("update purchase %d: %w", p.ID, mapError(err))
	}
	return requireOneRow(res, "update purchase", p.ID)
}

// DeletePurchase removes a purchase. ErrNotFound if no row has the ID.
func (s *Store) DeletePurchase(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM purchases WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete purchase %d: %w", id, mapError(err))
	}
	return requireOneRow(res, "delete purchase", id)
}
