package analytics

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
	ConsumerGroup   = "dailysync-analytics"
	DeadLetterTopic = "dailysync.analytics.dlq"

	consumerName = "analytics"
)

type changeKind int

const (
	setDay changeKind = iota + 1
	removeDay
	removeHabit
	setGoal
	clearGoal
)

type change struct {
	kind       changeKind
	sequence   int64
	userID     string
	habitID    string
	day        time.Time
	value      string
	comparison goals.Comparison
	target     string
}

type outcome int

const (
	applied outcome = iota + 1
	stale
	habitGone
	duplicate
)

func (o outcome) String() string {
	switch o {
	case applied:
		return "applied"
	case stale:
		return "stale"
	case habitGone:
		return "habit_gone"
	default:
		return metrics.OutcomeDuplicate
	}
}

func (o outcome) message() string {
	switch o {
	case applied:
		return "applied event"
	case stale:
		return "skipped stale event, a newer change already applies"
	case habitGone:
		return "skipped event, the habit was deleted"
	default:
		return "skipped duplicate event"
	}
}

type Projector struct {
	pool     *pgxpool.Pool
	consumer string
	metrics  *metrics.EventMetrics
}

func NewProjector(pool *pgxpool.Pool, m *metrics.EventMetrics) *Projector {
	outcomes := []string{applied.String(), stale.String(), habitGone.String(), duplicate.String()}
	for _, t := range []string{lifestyle.EventEntryLogged, lifestyle.EventEntryDeleted, lifestyle.EventHabitDeleted, goals.EventGoalSet, goals.EventGoalCleared} {
		m.Expect(t, outcomes...)
	}

	return &Projector{pool: pool, consumer: consumerName, metrics: m}
}

func (p *Projector) Handle(ctx context.Context, value []byte) error {
	ev, err := outbox.ParseEnvelope(value)
	if err != nil {
		return failure.Permanent(fmt.Errorf("analytics: unreadable event: %w", err))
	}

	c, err := changeFor(ev)
	if err != nil {
		return failure.Permanent(fmt.Errorf("analytics: %s %s: %w", ev.EventType, ev.EventID, err))
	}
	if c == nil {
		p.metrics.Handled(ev.EventType, metrics.OutcomeIgnored)
		return nil
	}

	var result outcome
	err = pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		first, err := markProcessed(ctx, tx, p.consumer, ev.EventID)
		if err != nil {
			return err
		}
		if !first {
			result = duplicate
			return nil
		}

		result, err = apply(ctx, tx, *c)
		return err
	})

	switch {
	case isPermanent(err):
		return failure.Permanent(fmt.Errorf("analytics: %s %s, rejected by the database: %w", ev.EventType, ev.EventID, err))
	case err != nil:
		return fmt.Errorf("analytics: %s %s: %w", ev.EventType, ev.EventID, err)
	}

	p.metrics.Handled(ev.EventType, result.String())
	if result != duplicate {
		p.metrics.Age(ev.OccurredAt)
	}
	slog.InfoContext(ctx, result.message(),
		"event_type", ev.EventType, "event_id", ev.EventID, "sequence", ev.Sequence, "outcome", result.String())

	return nil
}

func apply(ctx context.Context, tx pgx.Tx, c change) (outcome, error) {
	gone, err := habitDeleted(ctx, tx, c.habitID)
	if err != nil {
		return 0, err
	}
	if gone {
		return habitGone, nil
	}

	switch c.kind {
	case removeHabit:
		return applied, deleteHabit(ctx, tx, c)
	case setGoal, clearGoal:
		return applyGoal(ctx, tx, c)
	}

	newest, err := claimDay(ctx, tx, c)
	if err != nil {
		return 0, err
	}
	if !newest {
		return stale, nil
	}

	switch c.kind {
	case setDay:
		return applied, upsertDay(ctx, tx, c)
	case removeDay:
		return applied, deleteDay(ctx, tx, c)
	}

	return 0, fmt.Errorf("unknown change kind %d", c.kind)
}

func applyGoal(ctx context.Context, tx pgx.Tx, c change) (outcome, error) {
	newest, err := claimGoal(ctx, tx, c)
	if err != nil {
		return 0, err
	}
	if !newest {
		return stale, nil
	}

	return applied, rebuildMonths(ctx, tx, c.habitID, nil)
}

func changeFor(ev outbox.Received) (*change, error) {
	c, err := decodeChange(ev)
	if c != nil {
		c.sequence = ev.Sequence
	}

	return c, err
}

func decodeChange(ev outbox.Received) (*change, error) {
	switch ev.EventType {
	case lifestyle.EventEntryLogged:
		var d lifestyle.EntryLogged
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.Value == "" {
			return nil, errors.New("value is missing")
		}
		return dayChange(setDay, d.UserID, d.HabitID, d.Date, d.Value.String())

	case lifestyle.EventEntryDeleted:
		var d lifestyle.EntryDeleted
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		return dayChange(removeDay, d.UserID, d.HabitID, d.Date, "")

	case lifestyle.EventHabitDeleted:
		var d lifestyle.HabitDeleted
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.UserID == "" || d.HabitID == "" {
			return nil, errors.New("user_id or habit_id is missing")
		}
		return &change{kind: removeHabit, userID: d.UserID, habitID: d.HabitID}, nil

	case goals.EventGoalSet:
		var d goals.GoalSet
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.UserID == "" || d.HabitID == "" {
			return nil, errors.New("user_id or habit_id is missing")
		}
		if d.Comparison != goals.AtLeast && d.Comparison != goals.AtMost {
			return nil, fmt.Errorf("comparison %q is not at_least or at_most", d.Comparison)
		}
		if d.Target == "" {
			return nil, errors.New("target is missing")
		}
		return &change{kind: setGoal, userID: d.UserID, habitID: d.HabitID, comparison: d.Comparison, target: d.Target.String()}, nil

	case goals.EventGoalCleared:
		var d goals.GoalCleared
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		if d.UserID == "" || d.HabitID == "" {
			return nil, errors.New("user_id or habit_id is missing")
		}
		return &change{kind: clearGoal, userID: d.UserID, habitID: d.HabitID}, nil
	}

	return nil, nil
}

func dayChange(kind changeKind, userID, habitID, date, value string) (*change, error) {
	if userID == "" || habitID == "" {
		return nil, errors.New("user_id or habit_id is missing")
	}

	day, err := time.Parse(dateLayout, date)
	if err != nil {
		return nil, fmt.Errorf("date %q is not YYYY-MM-DD", date)
	}

	return &change{kind: kind, userID: userID, habitID: habitID, day: day, value: value}, nil
}

func isPermanent(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	return strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23")
}
