package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mcrors/glidepath/internal/domain"
)

// ListCategories returns all categories, sorted by name.
func (s *Store) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, target_bp FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	var categories []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.TargetBP); err != nil {
			return nil, fmt.Errorf("list categories: %w", err)
		}
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return categories, nil
}

// GetCategory returns one category. ErrNotFound if no row has the ID.
func (s *Store) GetCategory(ctx context.Context, id int64) (domain.Category, error) {
	var c domain.Category
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, target_bp FROM categories WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.TargetBP)
	if err != nil {
		return c, fmt.Errorf("get category %d: %w", id, mapError(err))
	}
	return c, nil
}

// CreateCategory adds a category and returns its ID. ErrDuplicate if the
// name exists.
func (s *Store) CreateCategory(ctx context.Context, name string, targetBP int64) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO categories (name, target_bp) VALUES (?, ?)`, name, targetBP)
	if err != nil {
		return 0, fmt.Errorf("create category %q: %w", name, mapError(err))
	}
	return res.LastInsertId()
}

// UpdateCategory changes the name and the target of a category.
// ErrNotFound if no row has the ID, ErrDuplicate if the new name exists.
func (s *Store) UpdateCategory(ctx context.Context, c domain.Category) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE categories SET name = ?, target_bp = ? WHERE id = ?`, c.Name, c.TargetBP, c.ID)
	if err != nil {
		return fmt.Errorf("update category %d: %w", c.ID, mapError(err))
	}
	return requireOneRow(res, "update category", c.ID)
}

// DeleteCategory removes a category. ErrInUse if it holds an ETF,
// ErrNotFound if no row has the ID.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete category %d: %w", id, mapError(err))
	}
	return requireOneRow(res, "delete category", id)
}

// requireOneRow returns ErrNotFound if a change touched no row.
func requireOneRow(res sql.Result, op string, id int64) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s %d: %w", op, id, err)
	}
	if n == 0 {
		return fmt.Errorf("%s %d: %w", op, id, ErrNotFound)
	}
	return nil
}
