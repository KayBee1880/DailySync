package lifestyle

import (
	"encoding/json"
	"testing"
	"time"

	"dailysync/internal/platform/outbox"
)

func TestEntryLoggedMessage(t *testing.T) {
	note := "felt great"
	e := Entry{
		ID:      "33333333-3333-3333-3333-333333333333",
		HabitID: someHabitID,
		Date:    time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC),
		Value:   "2.50",
		Note:    &note,
	}

	m := entryLoggedMessage(someUserID, MetricQuantity, e, true)

	if m.Topic != EntriesTopic || m.EventType != EventEntryLogged {
		t.Errorf("topic/type = %q/%q; want %q/%q", m.Topic, m.EventType, EntriesTopic, EventEntryLogged)
	}
	if m.Key != someUserID {
		t.Errorf("key = %q; want the user ID so one user's events stay in order", m.Key)
	}

	raw, err := json.Marshal(m.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := map[string]any{
		"user_id":     someUserID,
		"habit_id":    someHabitID,
		"entry_id":    e.ID,
		"metric_kind": "quantity",
		"date":        "2026-12-27",
		"value":       2.5,
		"created":     true,
	}
	for k, v := range want {
		if fields[k] != v {
			t.Errorf("%s = %v; want %v", k, fields[k], v)
		}
	}
	if _, ok := fields["note"]; ok {
		t.Error("event carries the note; free-text notes must stay out of the event stream")
	}
	if len(fields) != len(want) {
		t.Errorf("event has %d fields (%v); want exactly %d", len(fields), fields, len(want))
	}
}

func TestDeleteMessages(t *testing.T) {
	day := time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC)
	entryID := "33333333-3333-3333-3333-333333333333"

	cases := []struct {
		name string
		msg  func() outbox.Message
		typ  string
		want map[string]any
	}{
		{
			name: "entry deleted",
			msg:  func() outbox.Message { return entryDeletedMessage(someUserID, someHabitID, entryID, day) },
			typ:  EventEntryDeleted,
			want: map[string]any{"user_id": someUserID, "habit_id": someHabitID, "entry_id": entryID, "date": "2026-12-27"},
		},
		{
			name: "habit deleted",
			msg:  func() outbox.Message { return habitDeletedMessage(someUserID, someHabitID) },
			typ:  EventHabitDeleted,
			want: map[string]any{"user_id": someUserID, "habit_id": someHabitID},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.msg()

			if m.Topic != EntriesTopic || m.EventType != tc.typ || m.Key != someUserID {
				t.Fatalf("topic/type/key = %q/%q/%q; want %q/%q/%q", m.Topic, m.EventType, m.Key, EntriesTopic, tc.typ, someUserID)
			}

			raw, err := json.Marshal(m.Data)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}

			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if len(fields) != len(tc.want) {
				t.Errorf("event has %d fields (%v); want exactly %d", len(fields), fields, len(tc.want))
			}
			for k, v := range tc.want {
				if fields[k] != v {
					t.Errorf("%s = %v; want %v", k, fields[k], v)
				}
			}
		})
	}
}
