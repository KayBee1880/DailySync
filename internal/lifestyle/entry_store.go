package lifestyle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"dailysync/internal/platform/outbox"
)

const entryColumns = `id, habit_id, entry_date, value::text, note, created_at, updated_at`

func scanEntry(row pgx.Row) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.HabitID, &e.Date, &e.Value, &e.Note, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

func (s *store) upsertEntry(ctx context.Context, userID string, habit Habit, day time.Time, value string, note *string) (Entry, bool, error) {
	var e Entry
	var inserted bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`INSERT INTO entries (user_id, habit_id, entry_date, value, note)
			 VALUES ($1, $2, $3, $4, $5)
			 ON CONFLICT (habit_id, entry_date) DO UPDATE
			 SET value = EXCLUDED.value, note = EXCLUDED.note, updated_at = now()
			 WHERE entries.user_id = EXCLUDED.user_id
			 RETURNING `+entryColumns+`, created_at = updated_at`,
			userID, habit.ID, day, value, note,
		).Scan(&e.ID, &e.HabitID, &e.Date, &e.Value, &e.Note, &e.CreatedAt, &e.UpdatedAt, &inserted)

		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case pgErrorCode(err) == pgForeignKeyViolation:
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("lifestyle: upsert entry: %w", err)
		}

		return outbox.Enqueue(ctx, tx, entryLoggedMessage(userID, habit.MetricKind, e, inserted))
	})
	if err != nil {
		return Entry{}, false, err
	}

	return e, inserted, nil
}

func (s *store) listEntriesForHabit(ctx context.Context, userID, habitID string, from, to time.Time) ([]Entry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+entryColumns+`
		 FROM entries
		 WHERE user_id = $1 AND habit_id = $2 AND entry_date BETWEEN $3 AND $4
		 ORDER BY entry_date`,
		userID, habitID, from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select habit entries: %w", err)
	}

	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		return scanEntry(row)
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan habit entries: %w", err)
	}

	return entries, nil
}

func (s *store) listRecentEntries(ctx context.Context, userID, habitID string, upTo time.Time, limit int) ([]Entry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+entryColumns+`
		 FROM entries
		 WHERE user_id = $1 AND habit_id = $2 AND entry_date <= $3
		 ORDER BY entry_date DESC
		 LIMIT $4`,
		userID, habitID, upTo, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select recent entries: %w", err)
	}

	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		return scanEntry(row)
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan recent entries: %w", err)
	}

	return entries, nil
}

func (s *store) listRecentEntriesForHabits(ctx context.Context, userID string, habitIDs []string, upTo time.Time, limit int) (map[string][]Entry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT e.*
		 FROM unnest($2::uuid[]) AS h(id)
		 CROSS JOIN LATERAL (
		     SELECT `+entryColumns+`
		     FROM entries
		     WHERE user_id = $1 AND habit_id = h.id AND entry_date <= $3
		     ORDER BY entry_date DESC
		     LIMIT $4
		 ) e
		 ORDER BY e.habit_id, e.entry_date DESC`,
		userID, habitIDs, upTo, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select recent entries for habits: %w", err)
	}

	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		return scanEntry(row)
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan recent entries for habits: %w", err)
	}

	byHabit := make(map[string][]Entry, len(habitIDs))
	for _, e := range entries {
		byHabit[e.HabitID] = append(byHabit[e.HabitID], e)
	}

	return byHabit, nil
}

func (s *store) listEntriesForDay(ctx context.Context, userID string, day time.Time) ([]DayEntry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT e.id, e.habit_id, e.entry_date, e.value::text, e.note, e.created_at, e.updated_at,
		        h.name, h.metric_kind, h.unit
		 FROM entries e
		 JOIN habits h ON h.id = e.habit_id AND h.user_id = e.user_id
		 WHERE e.user_id = $1 AND e.entry_date = $2
		 ORDER BY lower(h.name)`,
		userID, day,
	)
	if err != nil {
		return nil, fmt.Errorf("lifestyle: select day entries: %w", err)
	}

	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DayEntry, error) {
		var d DayEntry
		err := row.Scan(
			&d.ID, &d.HabitID, &d.Date, &d.Value, &d.Note, &d.CreatedAt, &d.UpdatedAt,
			&d.HabitName, &d.MetricKind, &d.Unit,
		)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("lifestyle: scan day entries: %w", err)
	}

	return entries, nil
}

func (s *store) deleteEntry(ctx context.Context, userID, habitID string, day time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var entryID string
		err := tx.QueryRow(ctx,
			`DELETE FROM entries WHERE habit_id = $1 AND entry_date = $2 AND user_id = $3 RETURNING id`,
			habitID, day, userID,
		).Scan(&entryID)

		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("lifestyle: delete entry: %w", err)
		}

		return outbox.Enqueue(ctx, tx, entryDeletedMessage(userID, habitID, entryID, day))
	})
}
