package lifestyle

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"dailysync/internal/platform/outbox"
)

const habitColumns = `id, category_id, name, metric_kind, unit, created_at, updated_at`

func scanHabit(row pgx.Row) (Habit, error) {
	var h Habit
	err := row.Scan(&h.ID, &h.CategoryID, &h.Name, &h.MetricKind, &h.Unit, &h.CreatedAt, &h.UpdatedAt)
	return h, err
}

func habitWriteError(err error, action string) error {
	switch pgErrorCode(err) {
	case pgUniqueViolation:
		return ErrDuplicateName
	case pgForeignKeyViolation:
		return ErrCategoryNotFound
	}

	return fmt.Errorf("lifestyle: %s habit: %w", action, err)
}

func (s *store) createHabit(ctx context.Context, userID string, h Habit) (Habit, error) {
	created, err := scanHabit(s.pool.QueryRow(ctx,
		`INSERT INTO habits (user_id, category_id, name, metric_kind, unit)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+habitColumns,
		userID, h.CategoryID, h.Name, string(h.MetricKind), h.Unit,
	))
	if err != nil {
		return Habit{}, habitWriteError(err, "insert")
	}

	return created, nil
}

func (s *store) listHabits(ctx context.Context, userID, categoryID string) ([]Habit, error) {
	var categoryFilter *string
	if categoryID != "" {
		categoryFilter = &categoryID
	}

	rows, err := s.pool.Query(ctx,
		`SELECT `+habitColumns+`
		 FROM habits
		 WHERE user_id = $1 AND ($2::uuid IS NULL OR category_id = $2::uuid)
		 ORDER BY lower(name)`,
		userID, categoryFilter,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select habits: %w", err)
	}

	habits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Habit, error) {
		return scanHabit(row)
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan habits: %w", err)
	}

	return habits, nil
}

func (s *store) getHabit(ctx context.Context, userID, habitID string) (Habit, error) {
	h, err := scanHabit(s.pool.QueryRow(ctx,
		`SELECT `+habitColumns+` FROM habits WHERE id = $1 AND user_id = $2`,
		habitID, userID,
	))

	if errors.Is(err, pgx.ErrNoRows) {
		return Habit{}, ErrNotFound
	}
	if err != nil {
		return Habit{}, fmt.Errorf("lifestyle: select habit: %w", err)
	}

	return h, nil
}

func (s *store) updateHabit(ctx context.Context, userID string, h Habit) (Habit, error) {
	updated, err := scanHabit(s.pool.QueryRow(ctx,
		`UPDATE habits
		 SET category_id = $3, name = $4, unit = $5, updated_at = now()
		 WHERE id = $1 AND user_id = $2
		 RETURNING `+habitColumns,
		h.ID, userID, h.CategoryID, h.Name, h.Unit,
	))

	if errors.Is(err, pgx.ErrNoRows) {
		return Habit{}, ErrNotFound
	}
	if err != nil {
		return Habit{}, habitWriteError(err, "update")
	}

	return updated, nil
}

func (s *store) deleteHabit(ctx context.Context, userID, habitID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`DELETE FROM habits WHERE id = $1 AND user_id = $2`,
			habitID, userID,
		)
		if err != nil {
			return fmt.Errorf("lifestyle: delete habit: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}

		return outbox.Enqueue(ctx, tx, habitDeletedMessage(userID, habitID))
	})
}
