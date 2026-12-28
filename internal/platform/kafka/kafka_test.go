package kafka

import (
	"testing"
	"time"

	"dailysync/internal/platform/outbox"
)

func TestToRecords(t *testing.T) {
	events := []outbox.Event{
		{ID: 1, EventID: "e1", Topic: "dailysync.entries", Key: "user-a", EventType: "EntryLogged", Payload: []byte(`{"n":1}`), CreatedAt: time.Now()},
		{ID: 2, EventID: "e2", Topic: "dailysync.entries", Key: "user-b", EventType: "EntryLogged", Payload: []byte(`{"n":2}`), CreatedAt: time.Now()},
	}

	records, err := toRecords(events)
	if err != nil {
		t.Fatalf("toRecords: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records; want 2", len(records))
	}

	for i, r := range records {
		e := events[i]
		if r.Topic != e.Topic {
			t.Errorf("record %d topic = %q; want %q", i, r.Topic, e.Topic)
		}
		if string(r.Key) != e.Key {
			t.Errorf("record %d key = %q; want the partition key %q", i, r.Key, e.Key)
		}

		headers := map[string]string{}
		for _, h := range r.Headers {
			headers[h.Key] = string(h.Value)
		}
		if headers["event_id"] != e.EventID || headers["event_type"] != e.EventType {
			t.Errorf("record %d headers = %v; want event_id %q and event_type %q", i, headers, e.EventID, e.EventType)
		}
	}
}

func TestToRecordsKeepsOutboxOrder(t *testing.T) {
	var events []outbox.Event
	for _, id := range []string{"e1", "e2", "e3"} {
		events = append(events, outbox.Event{EventID: id, Topic: "t", Key: "same-user", EventType: "X", Payload: []byte(`{}`)})
	}

	records, err := toRecords(events)
	if err != nil {
		t.Fatalf("toRecords: %v", err)
	}
	for i, r := range records {
		if got := string(r.Headers[0].Value); got != events[i].EventID {
			t.Fatalf("record %d is %s; want %s, in outbox order", i, got, events[i].EventID)
		}
	}
}

func TestToRecordsFailsWholeBatchOnBadPayload(t *testing.T) {
	events := []outbox.Event{
		{EventID: "ok", Topic: "t", Key: "k", EventType: "X", Payload: []byte(`{}`)},
		{EventID: "bad", Topic: "t", Key: "k", EventType: "X", Payload: []byte(`{oops`)},
	}

	if _, err := toRecords(events); err == nil {
		t.Fatal("toRecords succeeded with an invalid payload; want the batch rejected so none of it is marked published")
	}
}
