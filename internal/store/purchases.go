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
