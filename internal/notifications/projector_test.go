package notifications

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/failure"
	"dailysync/internal/platform/metrics"
	"dailysync/internal/platform/outbox"
)

func received(t *testing.T, eventType string, occurred time.Time, data any) outbox.Received {
	t.Helper()

	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	return outbox.Received{EventID: "f88c11ee-7c7d-4d02-8e31-abf949e74d53", EventType: eventType, OccurredAt: occurred, Data: raw}
}

func TestEventForEntryLogged(t *testing.T) {
	occurred := time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC)
	e, err := eventFor(received(t, lifestyle.EventEntryLogged, occurred, lifestyle.EntryLogged{
		UserID: someUserID, HabitID: someHabitID, Date: "2026-12-20", Value: "1",
	}))
	if err != nil {
		t.Fatalf("eventFor: %v", err)
	}
	if e.kind != entryLogged || e.userID != someUserID || e.habitID != someHabitID {
		t.Fatalf("event = %+v; want entryLogged for the user and habit", e)
	}
	if e.anchor.Format(dateLayout) != "2026-12-28" {
		t.Fatalf("anchor = %s; want the event's day, 2026-12-28, for a backfilled entry", e.anchor.Format(dateLayout))
	}
}

func TestEventForHabitDeleted(t *testing.T) {
	e, err := eventFor(received(t, lifestyle.EventHabitDeleted, time.Now(), lifestyle.HabitDeleted{UserID: someUserID, HabitID: someHabitID}))
	if err != nil || e.kind != habitDeleted || e.habitID != someHabitID {
		t.Fatalf("event = %+v, err = %v; want habitDeleted", e, err)
	}
}

func TestEventForIgnoresEventsNotificationsDontUse(t *testing.T) {
	e, err := eventFor(received(t, lifestyle.EventEntryDeleted, time.Now(), lifestyle.EntryDeleted{UserID: someUserID, HabitID: someHabitID, Date: "2026-12-28"}))
	if e != nil || err != nil {
		t.Fatalf("event = %+v, err = %v; a deleted entry must not retract or create anything", e, err)
	}
}

func TestEventForRejectsBadData(t *testing.T) {
	now := time.Now()
	cases := map[string]outbox.Received{
		"not an object": {EventType: lifestyle.EventEntryLogged, OccurredAt: now, Data: json.RawMessage(`"x"`)},
		"no habit":      received(t, lifestyle.EventEntryLogged, now, lifestyle.EntryLogged{UserID: someUserID, Date: "2026-12-28"}),
		"bad date":      received(t, lifestyle.EventEntryLogged, now, lifestyle.EntryLogged{UserID: someUserID, HabitID: someHabitID, Date: "28.12.2026"}),
		"no user":       received(t, lifestyle.EventHabitDeleted, now, lifestyle.HabitDeleted{HabitID: someHabitID}),
	}

	for name, ev := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := eventFor(ev); err == nil {
				t.Fatal("eventFor succeeded; want an error")
			}
		})
	}
}

func envelope(t *testing.T, eventType, payload string) []byte {
	t.Helper()

	value, err := outbox.Envelope(outbox.Event{
		EventID: "f88c11ee-7c7d-4d02-8e31-abf949e74d53", EventType: eventType, Payload: []byte(payload), CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("envelope: %v", err)
	}

	return value
}

func TestHandleReportsBadEventsAsPermanent(t *testing.T) {
	cases := map[string][]byte{
		"unreadable": []byte(`{"event_id":"not-a-uuid"}`),
		"bad data":   envelope(t, lifestyle.EventHabitDeleted, `{"habit_id":"`+someHabitID+`"}`),
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			err := NewProjector(nil, nil, nil, nil).Handle(context.Background(), value)
			if !failure.IsPermanent(err) {
				t.Fatalf("Handle = %v; want a permanent error so the event is dead-lettered without retries", err)
			}
		})
	}
}

func TestHandleIgnoresEventsNotificationsDoNotUse(t *testing.T) {
	value := envelope(t, lifestyle.EventEntryDeleted, `{"user_id":"`+someUserID+`","habit_id":"`+someHabitID+`","date":"2026-12-28"}`)
	reg := prometheus.NewRegistry()
	if err := NewProjector(nil, nil, nil, metrics.NewEventMetrics(reg, consumerName)).Handle(context.Background(), value); err != nil {
		t.Fatalf("Handle = %v; want nil for an event notifications don't use", err)
	}

	if got, nonZero := handledCount(t, reg, "EntryDeleted", metrics.OutcomeIgnored); got != 1 || nonZero != 1 {
		t.Fatalf("ignored = %v, non-zero series = %d; want 1 and 1", got, nonZero)
	}
}

func handledCount(t *testing.T, reg *prometheus.Registry, eventType, outcome string) (float64, int) {
	t.Helper()

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	var value float64
	nonZero := 0
	for _, mf := range families {
		if mf.GetName() != "dailysync_events_handled_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			v := m.GetCounter().GetValue()
			if v > 0 {
				nonZero++
			}
			if labels["event_type"] == eventType && labels["outcome"] == outcome {
				value = v
			}
		}
	}

	return value, nonZero
}
