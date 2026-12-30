package goals

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/platform/outbox"
)

const (
	pgForeignKeyViolation = "23503"
	goalColumns           = `habit_id, comparison, target::text, created_at, updated_at`
)

type store struct {
	pool *pgxpool.Pool
}

func (s *store) upsertGoal(ctx context.Context, userID, habitID string, comparison Comparison, target string) (Goal, bool, error) {
	var g Goal
	var inserted bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO goals (habit_id, user_id, comparison, target)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (habit_id) DO UPDATE
			 SET comparison = EXCLUDED.comparison, target = EXCLUDED.target, updated_at = now()
			 WHERE goals.user_id = EXCLUDED.user_id
			 RETURNING `+goalColumns+`, created_at = updated_at`,
			habitID, userID, string(comparison), target,
		).Scan(&g.HabitID, &g.Comparison, &g.Target, &g.CreatedAt, &g.UpdatedAt, &inserted); err != nil {
			return err
		}

		return outbox.Enqueue(ctx, tx, goalSetMessage(userID, g))
	})

	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Goal{}, false, ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation:
		return Goal{}, false, ErrNotFound
	case err != nil:
		return Goal{}, false, fmt.Errorf("goals: upsert goal: %w", err)
	}

	return g, inserted, nil
}

func (s *store) getGoal(ctx context.Context, userID, habitID string) (Goal, error) {
	var g Goal
	err := s.pool.QueryRow(ctx,
		`SELECT `+goalColumns+` FROM goals WHERE habit_id = $1 AND user_id = $2`,
		habitID, userID,
	).Scan(&g.HabitID, &g.Comparison, &g.Target, &g.CreatedAt, &g.UpdatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return Goal{}, ErrNotFound
	}
	if err != nil {
		return Goal{}, fmt.Errorf("goals: select goal: %w", err)
	}

	return g, nil
}

func (s *store) listGoals(ctx context.Context, userID string, habitIDs []string) (map[string]Goal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+goalColumns+` FROM goals WHERE user_id = $1 AND habit_id = ANY($2::uuid[])`,
		userID, habitIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("goals: select goals: %w", err)
	}

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Goal, error) {
		var g Goal
		err := row.Scan(&g.HabitID, &g.Comparison, &g.Target, &g.CreatedAt, &g.UpdatedAt)
		return g, err
	})
	if err != nil {
		return nil, fmt.Errorf("goals: scan goals: %w", err)
	}

	goals := make(map[string]Goal, len(list))
	for _, g := range list {
		goals[g.HabitID] = g
	}

	return goals, nil
}

func (s *store) deleteGoal(ctx context.Context, userID, habitID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`DELETE FROM goals WHERE habit_id = $1 AND user_id = $2`,
			habitID, userID,
		)
		if err != nil {
			return fmt.Errorf("goals: delete goal: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}

		return outbox.Enqueue(ctx, tx, goalClearedMessage(userID, habitID))
	})
}
