package store

import (
	"context"
	"fmt"

	"github.com/mcrors/glidepath/internal/domain"
)

// ListETFs returns all ETFs, sorted by ticker.
func (s *Store) ListETFs(ctx context.Context) ([]domain.ETF, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ticker, name, exchange, category_id, is_default
		FROM etfs
		ORDER BY ticker, exchange`)
	if err != nil {
		return nil, fmt.Errorf("list etfs: %w", err)
	}
	defer rows.Close()

	var etfs []domain.ETF
	for rows.Next() {
		var e domain.ETF
		if err := rows.Scan(&e.ID, &e.Ticker, &e.Name, &e.Exchange, &e.CategoryID, &e.IsDefault); err != nil {
			return nil, fmt.Errorf("list etfs: %w", err)
		}
		etfs = append(etfs, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list etfs: %w", err)
	}
	return etfs, nil
}
