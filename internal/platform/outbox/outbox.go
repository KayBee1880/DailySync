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

type Received struct {
	EventID    string
	EventType  string
	Sequence   int64
	OccurredAt time.Time
	Data       json.RawMessage
}

type envelope struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	Sequence   int64           `json:"sequence,omitempty"`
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
		Sequence:   e.ID,
		OccurredAt: e.CreatedAt.UTC(),
		Data:       json.RawMessage(e.Payload),
	})
}

func ParseEnvelope(value []byte) (Received, error) {
	var env envelope
	if err := json.Unmarshal(value, &env); err != nil {
		return Received{}, fmt.Errorf("outbox: decode envelope: %w", err)
	}

	switch {
	case !isUUID(env.EventID):
		return Received{}, fmt.Errorf("outbox: envelope event_id %q is not a UUID", env.EventID)
	case env.EventType == "":
		return Received{}, fmt.Errorf("outbox: envelope %s has no event_type", env.EventID)
	case env.Sequence < 0:
		return Received{}, fmt.Errorf("outbox: envelope %s has a negative sequence %d", env.EventID, env.Sequence)
	case env.OccurredAt.IsZero():
		return Received{}, fmt.Errorf("outbox: envelope %s has no occurred_at", env.EventID)
	case len(env.Data) == 0 || string(env.Data) == "null":
		return Received{}, fmt.Errorf("outbox: envelope %s has no data", env.EventID)
	}

	return Received{
		EventID:    env.EventID,
		EventType:  env.EventType,
		Sequence:   env.Sequence,
		OccurredAt: env.OccurredAt,
		Data:       env.Data,
	}, nil
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9') && !('a' <= c && c <= 'f') && !('A' <= c && c <= 'F') {
				return false
			}
		}
	}

	return true
}
