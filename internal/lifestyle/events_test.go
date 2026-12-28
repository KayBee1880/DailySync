package lifestyle

import (
	"encoding/json"
	"testing"
	"time"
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
