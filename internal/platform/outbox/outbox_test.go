package outbox

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMarshalDataRequiresRoutingFields(t *testing.T) {
	cases := []Message{
		{Key: "u", EventType: "X", Data: 1},
		{Topic: "t", EventType: "X", Data: 1},
		{Topic: "t", Key: "u", Data: 1},
	}

	for _, m := range cases {
		if _, err := marshalData(m); err == nil {
			t.Errorf("marshalData(%+v) succeeded; want an error for the missing field", m)
		}
	}
}

func TestMarshalDataRejectsUnencodableData(t *testing.T) {
	m := Message{Topic: "t", Key: "u", EventType: "X", Data: make(chan int)}
	if _, err := marshalData(m); err == nil {
		t.Fatal("marshalData accepted a channel; want an error before anything is written")
	}
}

func TestMarshalData(t *testing.T) {
	m := Message{Topic: "t", Key: "u", EventType: "X", Data: map[string]int{"value": 8}}

	got, err := marshalData(m)
	if err != nil {
		t.Fatalf("marshalData: %v", err)
	}
	if string(got) != `{"value":8}` {
		t.Fatalf("payload = %s; want the data alone, with no envelope", got)
	}
}

func TestEnvelope(t *testing.T) {
	created := time.Date(2026, time.December, 27, 19, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	e := Event{
		EventID:   "33333333-3333-3333-3333-333333333333",
		EventType: "EntryLogged",
		Payload:   []byte(`{"value":8}`),
		CreatedAt: created,
	}

	raw, err := Envelope(e)
	if err != nil {
		t.Fatalf("Envelope: %v", err)
	}

	var got struct {
		EventID    string          `json:"event_id"`
		EventType  string          `json:"event_type"`
		OccurredAt string          `json:"occurred_at"`
		Data       json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("envelope is not valid JSON: %v (%s)", err, raw)
	}

	if got.EventID != e.EventID || got.EventType != e.EventType {
		t.Errorf("id/type = %q/%q; want %q/%q", got.EventID, got.EventType, e.EventID, e.EventType)
	}
	if got.OccurredAt != "2026-12-27T17:30:00Z" {
		t.Errorf("occurred_at = %q; want the time converted to UTC", got.OccurredAt)
	}
	if string(got.Data) != `{"value":8}` {
		t.Errorf("data = %s; want the payload embedded as JSON, not as a string", got.Data)
	}
}

func TestEnvelopeRejectsInvalidPayload(t *testing.T) {
	if _, err := Envelope(Event{EventID: "x", Payload: []byte(`{not json`)}); err == nil {
		t.Fatal("Envelope accepted an invalid payload; want an error")
	}
}
