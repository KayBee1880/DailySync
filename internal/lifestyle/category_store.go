package lifestyle

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const categoryColumns = `id, name, created_at, updated_at`

func scanCategory(row pgx.Row) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *store) createCategory(ctx context.Context, userID, name string) (Category, error) {
	c, err := scanCategory(s.pool.QueryRow(ctx,
		`INSERT INTO categories (user_id, name)
		 VALUES ($1, $2)
		 RETURNING `+categoryColumns,
		userID, name,
	))

	if pgErrorCode(err) == pgUniqueViolation {
		return Category{}, ErrDuplicateName
	}
	if err != nil {
		return Category{}, fmt.Errorf("lifestyle: insert category: %w", err)
	}

	return c, nil
}

func (s *store) listCategories(ctx context.Context, userID string) ([]Category, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+categoryColumns+`
		 FROM categories
		 WHERE user_id = $1
		 ORDER BY lower(name)`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select categories: %w", err)
	}

	categories, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Category, error) {
		return scanCategory(row)
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan categories: %w", err)
	}

	return categories, nil
}

func (s *store) renameCategory(ctx context.Context, userID, categoryID, name string) (Category, error) {
	c, err := scanCategory(s.pool.QueryRow(ctx,
		`UPDATE categories
		 SET name = $3, updated_at = now()
		 WHERE id = $1 AND user_id = $2
		 RETURNING `+categoryColumns,
		categoryID, userID, name,
	))

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Category{}, ErrNotFound
	case pgErrorCode(err) == pgUniqueViolation:
		return Category{}, ErrDuplicateName
	case err != nil:
		return Category{}, fmt.Errorf("lifestyle: update category: %w", err)
	}

	return c, nil
}

func (s *store) deleteCategory(ctx context.Context, userID, categoryID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM categories WHERE id = $1 AND user_id = $2`,
		categoryID, userID,
	)

	if pgErrorCode(err) == pgForeignKeyViolation {
		return ErrCategoryInUse
	}
	if err != nil {
		return fmt.Errorf("lifestyle: delete category: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
