package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Publisher interface {
	Publish(ctx context.Context, events []Event) error
}

type Relay struct {
	pool      *pgxpool.Pool
	publisher Publisher
	batchSize int
	interval  time.Duration
	metrics   *RelayMetrics
}

func NewRelay(pool *pgxpool.Pool, publisher Publisher, batchSize int, interval time.Duration, m *RelayMetrics) *Relay {
	return &Relay{pool: pool, publisher: publisher, batchSize: batchSize, interval: interval, metrics: m}
}

func (r *Relay) Run(ctx context.Context) error {
	for {
		n, err := r.publishBatch(ctx)
		if ctx.Err() != nil {
			return nil
		}
		r.metrics.batch(n, err)
		if err != nil {
			slog.ErrorContext(ctx, "outbox publish failed", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "published events", "count", n)
		}

		if err == nil && n == r.batchSize {
			continue
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(r.interval):
		}
	}
}

func (r *Relay) publishBatch(ctx context.Context) (int, error) {
	var published int
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id, event_id, topic, partition_key, event_type, payload, created_at
			 FROM outbox
			 WHERE published_at IS NULL
			 ORDER BY id
			 LIMIT $1
			 FOR UPDATE SKIP LOCKED`,
			r.batchSize,
		)
		if err != nil {
			return fmt.Errorf("select unpublished: %w", err)
		}

		events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
			var e Event
			err := row.Scan(&e.ID, &e.EventID, &e.Topic, &e.Key, &e.EventType, &e.Payload, &e.CreatedAt)
			return e, err
		})
		if err != nil {
			return fmt.Errorf("scan unpublished: %w", err)
		}
		if len(events) == 0 {
			return nil
		}

		if err := r.publisher.Publish(ctx, events); err != nil {
			return fmt.Errorf("publish %d event(s): %w", len(events), err)
		}

		ids := make([]int64, len(events))
		for i, e := range events {
			ids[i] = e.ID
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, ids); err != nil {
			return fmt.Errorf("mark published: %w", err)
		}

		published = len(events)
		return nil
	})
	if err != nil {
		return 0, err
	}

	return published, nil
}
