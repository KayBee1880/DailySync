package goals

import (
	"encoding/json"
	"testing"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/outbox"
)

func messageFields(t *testing.T, m outbox.Message) map[string]any {
	t.Helper()

	raw, err := json.Marshal(m.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	return fields
}

func assertRouting(t *testing.T, m outbox.Message, eventType string) {
	t.Helper()

	if m.Topic != lifestyle.EntriesTopic || m.EventType != eventType {
		t.Errorf("topic/type = %q/%q; want %q/%q", m.Topic, m.EventType, lifestyle.EntriesTopic, eventType)
	}
	if m.Key != someUserID {
		t.Errorf("key = %q; want the user ID, so goal and entry events for a user share a partition", m.Key)
	}
}

func TestGoalSetMessage(t *testing.T) {
	m := goalSetMessage(someUserID, Goal{HabitID: someHabitID, Comparison: AtLeast, Target: "8.00"})
	assertRouting(t, m, EventGoalSet)

	fields := messageFields(t, m)
	want := map[string]any{
		"user_id":    someUserID,
		"habit_id":   someHabitID,
		"comparison": "at_least",
		"target":     8.0,
	}
	for k, v := range want {
		if fields[k] != v {
			t.Errorf("%s = %v; want %v", k, fields[k], v)
		}
	}
	if len(fields) != len(want) {
		t.Errorf("event has %d fields (%v); want exactly %d", len(fields), fields, len(want))
	}
}

func TestGoalSetMessageKeepsFractions(t *testing.T) {
	fields := messageFields(t, goalSetMessage(someUserID, Goal{HabitID: someHabitID, Comparison: AtMost, Target: "2.50"}))
	if fields["target"] != 2.5 || fields["comparison"] != "at_most" {
		t.Fatalf("target/comparison = %v/%v; want 2.5/at_most", fields["target"], fields["comparison"])
	}
}

func TestGoalClearedMessage(t *testing.T) {
	m := goalClearedMessage(someUserID, someHabitID)
	assertRouting(t, m, EventGoalCleared)

	fields := messageFields(t, m)
	if fields["user_id"] != someUserID || fields["habit_id"] != someHabitID || len(fields) != 2 {
		t.Fatalf("fields = %v; want exactly user_id and habit_id", fields)
	}
}
