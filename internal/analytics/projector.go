package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/failure"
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
)

type change struct {
	kind    changeKind
	userID  string
	habitID string
	day     time.Time
	value   string
}

type Projector struct {
	pool     *pgxpool.Pool
	consumer string
}

func NewProjector(pool *pgxpool.Pool) *Projector {
	return &Projector{pool: pool, consumer: consumerName}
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
		return nil
	}

	var applied bool
	err = pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		first, err := markProcessed(ctx, tx, p.consumer, ev.EventID)
		if err != nil || !first {
			return err
		}

		applied = true
		return apply(ctx, tx, *c)
	})

	switch {
	case isPermanent(err):
		return failure.Permanent(fmt.Errorf("analytics: %s %s, rejected by the database: %w", ev.EventType, ev.EventID, err))
	case err != nil:
		return fmt.Errorf("analytics: %s %s: %w", ev.EventType, ev.EventID, err)
	case applied:
		log.Printf("analytics: applied %s %s", ev.EventType, ev.EventID)
	default:
		log.Printf("analytics: skipped duplicate %s %s", ev.EventType, ev.EventID)
	}

	return nil
}

func apply(ctx context.Context, tx pgx.Tx, c change) error {
	switch c.kind {
	case setDay:
		return upsertDay(ctx, tx, c)
	case removeDay:
		return deleteDay(ctx, tx, c)
	case removeHabit:
		return deleteHabit(ctx, tx, c)
	}

	return fmt.Errorf("unknown change kind %d", c.kind)
}

func changeFor(ev outbox.Received) (*change, error) {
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
