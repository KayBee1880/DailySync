package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type store struct {
	pool *pgxpool.Pool
}

func (s *store) list(ctx context.Context, userID string, unreadOnly bool, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, habit_id, kind, streak_days, habit_name, achieved_on, created_at, read_at
		 FROM notifications
		 WHERE user_id = $1 AND (NOT $2::boolean OR read_at IS NULL)
		 ORDER BY created_at DESC, id
		 LIMIT $3`,
		userID, unreadOnly, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("notifications: select: %w", err)
	}

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := row.Scan(&n.ID, &n.HabitID, &n.Kind, &n.StreakDays, &n.HabitName, &n.AchievedOn, &n.CreatedAt, &n.ReadAt)
		return n, err
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: scan: %w", err)
	}

	return list, nil
}

func (s *store) countUnread(ctx context.Context, userID string) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`,
		userID,
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("notifications: count unread: %w", err)
	}

	return n, nil
}

func (s *store) markRead(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE notifications SET read_at = coalesce(read_at, now()) WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return fmt.Errorf("notifications: mark read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func markProcessed(ctx context.Context, tx pgx.Tx, consumer, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		consumer, eventID,
	)
	if err != nil {
		return false, fmt.Errorf("record processed event: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}

func milestoneReachedSince(ctx context.Context, tx pgx.Tx, habitID string, days int, since time.Time) (bool, error) {
	var reached bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (
		     SELECT 1 FROM notifications
		     WHERE habit_id = $1 AND kind = $2 AND streak_days = $3 AND achieved_on >= $4
		 )`,
		habitID, KindStreakMilestone, days, since,
	).Scan(&reached)
	if err != nil {
		return false, fmt.Errorf("check earlier milestone: %w", err)
	}

	return reached, nil
}

func insertMilestone(ctx context.Context, tx pgx.Tx, n Notification, userID string) error {
	if _, err := tx.Exec(ctx,
		`INSERT INTO notifications (user_id, habit_id, kind, streak_days, habit_name, achieved_on)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, n.HabitID, n.Kind, n.StreakDays, n.HabitName, n.AchievedOn,
	); err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}

	return nil
}

func deleteForHabit(ctx context.Context, tx pgx.Tx, habitID string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM notifications WHERE habit_id = $1`, habitID); err != nil {
		return fmt.Errorf("delete habit notifications: %w", err)
	}

	return nil
}
