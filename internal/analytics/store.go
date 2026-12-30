package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const daysMet = `count(*) FILTER (WHERE CASE g.comparison
	WHEN 'at_least' THEN d.value >= g.target
	WHEN 'at_most' THEN d.value <= g.target
	ELSE d.value > 0
END)`

type store struct {
	pool *pgxpool.Pool
}

func (s *store) listWeeks(ctx context.Context, userID, habitID string, first, last time.Time) ([]Week, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT week_start, days_logged, total::text, round(total / days_logged, 2)::text
		 FROM analytics_weekly_summaries
		 WHERE user_id = $1 AND habit_id = $2 AND week_start BETWEEN $3 AND $4
		 ORDER BY week_start`,
		userID, habitID, first, last,
	)
	if err != nil {
		return nil, fmt.Errorf("analytics: select weeks: %w", err)
	}

	weeks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Week, error) {
		var w Week
		var average string
		err := row.Scan(&w.Start, &w.DaysLogged, &w.Total, &average)
		w.Average = &average
		return w, err
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: scan weeks: %w", err)
	}

	return weeks, nil
}

func (s *store) listMonths(ctx context.Context, userID, habitID string, first, last time.Time) ([]Month, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT month_start, days_logged, days_met, total::text, round(total / days_logged, 2)::text
		 FROM analytics_monthly_summaries
		 WHERE user_id = $1 AND habit_id = $2 AND month_start BETWEEN $3 AND $4
		 ORDER BY month_start`,
		userID, habitID, first, last,
	)
	if err != nil {
		return nil, fmt.Errorf("analytics: select months: %w", err)
	}

	months, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Month, error) {
		var m Month
		var average string
		err := row.Scan(&m.Start, &m.DaysLogged, &m.DaysMet, &m.Total, &average)
		m.Average = &average
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: scan months: %w", err)
	}

	return months, nil
}

func (s *store) weeksStarting(ctx context.Context, userID string, habitIDs []string, start time.Time) (map[string]Week, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT habit_id, week_start, days_logged, total::text, round(total / days_logged, 2)::text
		 FROM analytics_weekly_summaries
		 WHERE user_id = $1 AND habit_id = ANY($2::uuid[]) AND week_start = $3`,
		userID, habitIDs, start,
	)
	if err != nil {
		return nil, fmt.Errorf("analytics: select current weeks: %w", err)
	}

	weeks := make(map[string]Week)
	var habitID, average string
	var w Week
	if _, err := pgx.ForEachRow(rows, []any{&habitID, &w.Start, &w.DaysLogged, &w.Total, &average}, func() error {
		avg := average
		w.Average = &avg
		weeks[habitID] = w
		return nil
	}); err != nil {
		return nil, fmt.Errorf("analytics: scan current weeks: %w", err)
	}

	return weeks, nil
}

func (s *store) monthsStarting(ctx context.Context, userID string, habitIDs []string, start time.Time) (map[string]Month, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT habit_id, month_start, days_logged, days_met, total::text, round(total / days_logged, 2)::text
		 FROM analytics_monthly_summaries
		 WHERE user_id = $1 AND habit_id = ANY($2::uuid[]) AND month_start = $3`,
		userID, habitIDs, start,
	)
	if err != nil {
		return nil, fmt.Errorf("analytics: select current months: %w", err)
	}

	months := make(map[string]Month)
	var habitID, average string
	var m Month
	if _, err := pgx.ForEachRow(rows, []any{&habitID, &m.Start, &m.DaysLogged, &m.DaysMet, &m.Total, &average}, func() error {
		avg := average
		m.Average = &avg
		months[habitID] = m
		return nil
	}); err != nil {
		return nil, fmt.Errorf("analytics: scan current months: %w", err)
	}

	return months, nil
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

func habitDeleted(ctx context.Context, tx pgx.Tx, habitID string) (bool, error) {
	var deleted bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM analytics_deleted_habits WHERE habit_id = $1)`,
		habitID,
	).Scan(&deleted); err != nil {
		return false, fmt.Errorf("check deleted habit: %w", err)
	}

	return deleted, nil
}

func claimDay(ctx context.Context, tx pgx.Tx, c change) (bool, error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO analytics_day_versions (habit_id, entry_date, sequence)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (habit_id, entry_date) DO UPDATE
		 SET sequence = EXCLUDED.sequence, updated_at = now()
		 WHERE analytics_day_versions.sequence <= EXCLUDED.sequence`,
		c.habitID, c.day, c.sequence,
	)
	if err != nil {
		return false, fmt.Errorf("claim day version: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}

func claimGoal(ctx context.Context, tx pgx.Tx, c change) (bool, error) {
	var comparison, target *string
	if c.kind == setGoal {
		cmp := string(c.comparison)
		comparison, target = &cmp, &c.target
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO analytics_goals (habit_id, comparison, target, sequence)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (habit_id) DO UPDATE
		 SET comparison = EXCLUDED.comparison, target = EXCLUDED.target,
		     sequence = EXCLUDED.sequence, updated_at = now()
		 WHERE analytics_goals.sequence <= EXCLUDED.sequence`,
		c.habitID, comparison, target, c.sequence,
	)
	if err != nil {
		return false, fmt.Errorf("claim goal: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}

func upsertDay(ctx context.Context, tx pgx.Tx, c change) error {
	if _, err := tx.Exec(ctx,
		`INSERT INTO analytics_daily_values (habit_id, entry_date, user_id, value)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (habit_id, entry_date) DO UPDATE
		 SET value = EXCLUDED.value, updated_at = now()`,
		c.habitID, c.day, c.userID, c.value,
	); err != nil {
		return fmt.Errorf("upsert daily value: %w", err)
	}

	return refreshPeriods(ctx, tx, c)
}

func deleteDay(ctx context.Context, tx pgx.Tx, c change) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM analytics_daily_values WHERE habit_id = $1 AND entry_date = $2`,
		c.habitID, c.day,
	); err != nil {
		return fmt.Errorf("delete daily value: %w", err)
	}

	return refreshPeriods(ctx, tx, c)
}

func refreshPeriods(ctx context.Context, tx pgx.Tx, c change) error {
	if err := refreshWeek(ctx, tx, c.habitID, weekStart(c.day)); err != nil {
		return err
	}

	month := monthStart(c.day)
	return rebuildMonths(ctx, tx, c.habitID, &month)
}

func deleteHabit(ctx context.Context, tx pgx.Tx, c change) error {
	if _, err := tx.Exec(ctx,
		`INSERT INTO analytics_deleted_habits (habit_id, sequence) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		c.habitID, c.sequence,
	); err != nil {
		return fmt.Errorf("record deleted habit: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM analytics_day_versions WHERE habit_id = $1`, c.habitID); err != nil {
		return fmt.Errorf("delete habit day versions: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM analytics_daily_values WHERE habit_id = $1`, c.habitID); err != nil {
		return fmt.Errorf("delete habit daily values: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM analytics_weekly_summaries WHERE habit_id = $1`, c.habitID); err != nil {
		return fmt.Errorf("delete habit weekly summaries: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM analytics_monthly_summaries WHERE habit_id = $1`, c.habitID); err != nil {
		return fmt.Errorf("delete habit monthly summaries: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM analytics_goals WHERE habit_id = $1`, c.habitID); err != nil {
		return fmt.Errorf("delete habit goal: %w", err)
	}

	return nil
}

func refreshWeek(ctx context.Context, tx pgx.Tx, habitID string, start time.Time) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM analytics_weekly_summaries WHERE habit_id = $1 AND week_start = $2`,
		habitID, start,
	); err != nil {
		return fmt.Errorf("clear weekly summary: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO analytics_weekly_summaries (habit_id, week_start, user_id, days_logged, total)
		 SELECT habit_id, $2, user_id, count(*), sum(value)
		 FROM analytics_daily_values
		 WHERE habit_id = $1 AND entry_date BETWEEN $2 AND $3
		 GROUP BY habit_id, user_id`,
		habitID, start, start.AddDate(0, 0, 6),
	); err != nil {
		return fmt.Errorf("rebuild weekly summary: %w", err)
	}

	return nil
}

func rebuildMonths(ctx context.Context, tx pgx.Tx, habitID string, month *time.Time) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM analytics_monthly_summaries
		 WHERE habit_id = $1 AND ($2::date IS NULL OR month_start = $2)`,
		habitID, month,
	); err != nil {
		return fmt.Errorf("clear monthly summaries: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO analytics_monthly_summaries (habit_id, month_start, user_id, days_logged, days_met, total)
		 SELECT d.habit_id, date_trunc('month', d.entry_date)::date, d.user_id, count(*), `+daysMet+`, sum(d.value)
		 FROM analytics_daily_values d
		 LEFT JOIN analytics_goals g ON g.habit_id = d.habit_id
		 WHERE d.habit_id = $1
		   AND ($2::date IS NULL OR (d.entry_date >= $2 AND d.entry_date < $2::date + interval '1 month'))
		 GROUP BY d.habit_id, date_trunc('month', d.entry_date), d.user_id`,
		habitID, month,
	); err != nil {
		return fmt.Errorf("rebuild monthly summaries: %w", err)
	}

	return nil
}
