package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/failure"
	"dailysync/internal/platform/outbox"
)

func received(t *testing.T, eventType string, data any) outbox.Received {
	t.Helper()

	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	return outbox.Received{EventID: "f88c11ee-7c7d-4d02-8e31-abf949e74d53", EventType: eventType, Data: raw}
}

func TestChangeForEntryLogged(t *testing.T) {
	ev := received(t, lifestyle.EventEntryLogged, lifestyle.EntryLogged{
		UserID: someUserID, HabitID: someHabitID, EntryID: "e", MetricKind: lifestyle.MetricCount,
		Date: "2026-12-23", Value: "2.5", Created: true,
	})

	c, err := changeFor(ev)
	if err != nil {
		t.Fatalf("changeFor: %v", err)
	}
	if c.kind != setDay || c.userID != someUserID || c.habitID != someHabitID || c.value != "2.5" {
		t.Fatalf("change = %+v; want setDay for the user, habit and value", c)
	}
	if c.day.Format(dateLayout) != "2026-12-23" {
		t.Fatalf("day = %s; want 2026-12-23", c.day.Format(dateLayout))
	}
}

func TestChangeForDeletes(t *testing.T) {
	c, err := changeFor(received(t, lifestyle.EventEntryDeleted, lifestyle.EntryDeleted{
		UserID: someUserID, HabitID: someHabitID, EntryID: "e", Date: "2026-12-23",
	}))
	if err != nil || c.kind != removeDay || c.day.Format(dateLayout) != "2026-12-23" {
		t.Fatalf("entry deleted: change = %+v, err = %v; want removeDay for 2026-12-23", c, err)
	}

	c, err = changeFor(received(t, lifestyle.EventHabitDeleted, lifestyle.HabitDeleted{
		UserID: someUserID, HabitID: someHabitID,
	}))
	if err != nil || c.kind != removeHabit || c.habitID != someHabitID {
		t.Fatalf("habit deleted: change = %+v, err = %v; want removeHabit", c, err)
	}
}

func TestChangeForCarriesTheSequence(t *testing.T) {
	for _, eventType := range []string{lifestyle.EventEntryLogged, lifestyle.EventEntryDeleted, lifestyle.EventHabitDeleted} {
		ev := received(t, eventType, lifestyle.EntryLogged{
			UserID: someUserID, HabitID: someHabitID, Date: "2026-12-23", Value: "1",
		})
		ev.Sequence = 41

		c, err := changeFor(ev)
		if err != nil {
			t.Fatalf("%s: changeFor: %v", eventType, err)
		}
		if c.sequence != 41 {
			t.Fatalf("%s: sequence = %d; want 41 from the envelope", eventType, c.sequence)
		}
	}
}

func TestChangeForIgnoresOtherEventTypes(t *testing.T) {
	c, err := changeFor(received(t, "GoalChanged", map[string]string{"habit_id": someHabitID}))
	if c != nil || err != nil {
		t.Fatalf("change = %+v, err = %v; want nothing to do for an event analytics doesn't use", c, err)
	}
}

func TestChangeForRejectsBadData(t *testing.T) {
	cases := map[string]outbox.Received{
		"not an object": {EventType: lifestyle.EventEntryLogged, Data: json.RawMessage(`[1]`)},
		"no value": received(t, lifestyle.EventEntryLogged, map[string]string{
			"user_id": someUserID, "habit_id": someHabitID, "date": "2026-12-23",
		}),
		"bad date": received(t, lifestyle.EventEntryLogged, lifestyle.EntryLogged{
			UserID: someUserID, HabitID: someHabitID, Date: "23/12/2026", Value: "1",
		}),
		"no habit": received(t, lifestyle.EventEntryDeleted, lifestyle.EntryDeleted{
			UserID: someUserID, Date: "2026-12-23",
		}),
		"habit deleted without user": received(t, lifestyle.EventHabitDeleted, lifestyle.HabitDeleted{
			HabitID: someHabitID,
		}),
	}

	for name, ev := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := changeFor(ev); err == nil {
				t.Fatal("changeFor succeeded; want an error")
			}
		})
	}
}

func TestIsPermanent(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"invalid uuid text", &pgconn.PgError{Code: "22P02"}, true},
		{"check violation", fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "23514"}), true},
		{"serialization failure", &pgconn.PgError{Code: "40001"}, false},
		{"connection refused", errors.New("dial tcp: connection refused"), false},
		{"no error", nil, false},
	}

	for _, tc := range cases {
		if got := isPermanent(tc.err); got != tc.want {
			t.Errorf("%s: isPermanent = %v; want %v", tc.name, got, tc.want)
		}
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
		"unreadable": []byte("not json"),
		"bad data":   envelope(t, lifestyle.EventEntryLogged, `{"user_id":"`+someUserID+`","habit_id":"`+someHabitID+`","date":"23/12/2026","value":"1"}`),
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			err := NewProjector(nil).Handle(context.Background(), value)
			if !failure.IsPermanent(err) {
				t.Fatalf("Handle = %v; want a permanent error so the event is dead-lettered without retries", err)
			}
		})
	}
}

func TestHandleIgnoresEventTypesAnalyticsDoesNotUse(t *testing.T) {
	if err := NewProjector(nil).Handle(context.Background(), envelope(t, "GoalChanged", `{}`)); err != nil {
		t.Fatalf("Handle = %v; want nil for an event analytics doesn't use", err)
	}
}
