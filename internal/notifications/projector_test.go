package notifications

import (
	"encoding/json"
	"testing"
	"time"

	"dailysync/internal/lifestyle"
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
