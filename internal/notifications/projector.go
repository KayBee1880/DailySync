package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/failure"
	"dailysync/internal/platform/metrics"
	"dailysync/internal/platform/outbox"
)

const (
	ConsumerGroup   = "dailysync-notifications"
	DeadLetterTopic = "dailysync.notifications.dlq"

	consumerName = "notifications"
	dateLayout   = "2006-01-02"
)

type StreakSource interface {
	StreakOn(ctx context.Context, userID, habitID string, day time.Time) (goals.Streak, error)
}

type HabitSource interface {
	GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error)
}

type eventKind int

const (
	entryLogged eventKind = iota + 1
	habitDeleted
)

type event struct {
	kind    eventKind
	userID  string
	habitID string
	anchor  time.Time
}

type Projector struct {
	pool     *pgxpool.Pool
	consumer string
	streaks  StreakSource
	habits   HabitSource
	metrics  *metrics.EventMetrics
}

func NewProjector(pool *pgxpool.Pool, streaks StreakSource, habits HabitSource, m *metrics.EventMetrics) *Projector {
	m.Expect(lifestyle.EventEntryLogged, metrics.OutcomeDuplicate, "no_milestone", "milestone_created")
	m.Expect(lifestyle.EventHabitDeleted, metrics.OutcomeDuplicate, "habit_removed")

	return &Projector{pool: pool, consumer: consumerName, streaks: streaks, habits: habits, metrics: m}
}

func (p *Projector) Handle(ctx context.Context, value []byte) error {
	ev, err := outbox.ParseEnvelope(value)
	if err != nil {
		return failure.Permanent(fmt.Errorf("notifications: unreadable event: %w", err))
	}

	e, err := eventFor(ev)
	if err != nil {
		return failure.Permanent(fmt.Errorf("notifications: %s %s: %w", ev.EventType, ev.EventID, err))
	}
	if e == nil {
		p.metrics.Handled(ev.EventType, metrics.OutcomeIgnored)
		return nil
	}

	var outcome, message string
	var streakDays int
	err = pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		first, err := markProcessed(ctx, tx, p.consumer, ev.EventID)
		if err != nil {
			return err
		}
		if !first {
			outcome, message = metrics.OutcomeDuplicate, "skipped duplicate event"
			return nil
		}

		if e.kind == habitDeleted {
			outcome, message = "habit_removed", "removed the habit's notifications"
			return deleteForHabit(ctx, tx, e.habitID)
		}

		n, err := p.milestoneFor(ctx, tx, *e)
		if err != nil {
			return err
		}
		if n == nil {
			outcome, message = "no_milestone", "no new milestone"
			return nil
		}

		outcome, message, streakDays = "milestone_created", "created a streak notification", n.StreakDays
		return insertMilestone(ctx, tx, *n, e.userID)
	})

	switch {
	case isPermanent(err):
		return failure.Permanent(fmt.Errorf("notifications: %s %s, rejected by the database: %w", ev.EventType, ev.EventID, err))
	case err != nil:
		return fmt.Errorf("notifications: %s %s: %w", ev.EventType, ev.EventID, err)
	}

	p.metrics.Handled(ev.EventType, outcome)
	if outcome != metrics.OutcomeDuplicate {
		p.metrics.Age(ev.OccurredAt)
	}

	attrs := []any{"event_type", ev.EventType, "event_id", ev.EventID, "sequence", ev.Sequence, "outcome", outcome}
	if streakDays > 0 {
		attrs = append(attrs, "streak_days", streakDays)
	}
	slog.InfoContext(ctx, message, attrs...)

	return nil
}

func (p *Projector) milestoneFor(ctx context.Context, tx pgx.Tx, e event) (*Notification, error) {
	streak, err := p.streaks.StreakOn(ctx, e.userID, e.habitID, e.anchor)
	switch {
	case errors.Is(err, goals.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("streak: %w", err)
	}

	days := highestMilestone(streak.Current)
	start, ok := runStart(streak)
	if days == 0 || !ok {
		return nil, nil
	}

	reached, err := milestoneReachedSince(ctx, tx, e.habitID, days, start)
	if err != nil || reached {
		return nil, err
	}

	habit, err := p.habits.GetHabit(ctx, e.userID, e.habitID)
	switch {
	case errors.Is(err, lifestyle.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("habit: %w", err)
	}

	return &Notification{
		HabitID:    e.habitID,
		Kind:       KindStreakMilestone,
		StreakDays: days,
		HabitName:  habit.Name,
		AchievedOn: start.AddDate(0, 0, days-1),
	}, nil
}

func eventFor(ev outbox.Received) (*event, error) {
	switch ev.EventType {
	case lifestyle.EventEntryLogged:
		var d lifestyle.EntryLogged
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.UserID == "" || d.HabitID == "" {
			return nil, errors.New("user_id or habit_id is missing")
		}

		day, err := time.Parse(dateLayout, d.Date)
		if err != nil {
			return nil, fmt.Errorf("date %q is not YYYY-MM-DD", d.Date)
		}

		return &event{kind: entryLogged, userID: d.UserID, habitID: d.HabitID, anchor: anchorDay(ev.OccurredAt, day)}, nil

	case lifestyle.EventHabitDeleted:
		var d lifestyle.HabitDeleted
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.UserID == "" || d.HabitID == "" {
			return nil, errors.New("user_id or habit_id is missing")
		}

		return &event{kind: habitDeleted, userID: d.UserID, habitID: d.HabitID}, nil
	}

	return nil, nil
}

func isPermanent(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	return strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23")
}
