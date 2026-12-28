package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type Message struct {
	Topic     string
	Key       string
	EventType string
	Data      any
}

type Event struct {
	ID        int64
	EventID   string
	Topic     string
	Key       string
	EventType string
	Payload   []byte
	CreatedAt time.Time
}

type envelope struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

func Enqueue(ctx context.Context, tx pgx.Tx, m Message) error {
	payload, err := marshalData(m)
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox (topic, partition_key, event_type, payload) VALUES ($1, $2, $3, $4)`,
		m.Topic, m.Key, m.EventType, string(payload),
	); err != nil {
		return fmt.Errorf("outbox: insert %s: %w", m.EventType, err)
	}

	return nil
}

func marshalData(m Message) ([]byte, error) {
	if m.Topic == "" || m.Key == "" || m.EventType == "" {
		return nil, fmt.Errorf("outbox: message needs a topic, key and event type, got %q, %q, %q", m.Topic, m.Key, m.EventType)
	}

	payload, err := json.Marshal(m.Data)
	if err != nil {
		return nil, fmt.Errorf("outbox: marshal %s: %w", m.EventType, err)
	}

	return payload, nil
}

func Envelope(e Event) ([]byte, error) {
	if !json.Valid(e.Payload) {
		return nil, fmt.Errorf("outbox: event %s has an invalid JSON payload", e.EventID)
	}

	return json.Marshal(envelope{
		EventID:    e.EventID,
		EventType:  e.EventType,
		OccurredAt: e.CreatedAt.UTC(),
		Data:       json.RawMessage(e.Payload),
	})
}
