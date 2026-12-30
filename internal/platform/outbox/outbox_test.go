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
		ID:        57,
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
		Sequence   int64           `json:"sequence"`
		OccurredAt string          `json:"occurred_at"`
		Data       json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("envelope is not valid JSON: %v (%s)", err, raw)
	}

	if got.EventID != e.EventID || got.EventType != e.EventType {
		t.Errorf("id/type = %q/%q; want %q/%q", got.EventID, got.EventType, e.EventID, e.EventType)
	}
	if got.Sequence != 57 {
		t.Errorf("sequence = %d; want the outbox row id, 57", got.Sequence)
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

func TestParseEnvelopeRoundTrip(t *testing.T) {
	e := Event{
		ID:        58,
		EventID:   "f88c11ee-7c7d-4d02-8e31-abf949e74d53",
		EventType: "EntryLogged",
		Payload:   []byte(`{"value":20}`),
		CreatedAt: time.Date(2026, time.December, 27, 19, 33, 29, 0, time.UTC),
	}

	value, err := Envelope(e)
	if err != nil {
		t.Fatalf("Envelope: %v", err)
	}

	got, err := ParseEnvelope(value)
	if err != nil {
		t.Fatalf("ParseEnvelope: %v", err)
	}
	if got.EventID != e.EventID || got.EventType != e.EventType || got.Sequence != e.ID || !got.OccurredAt.Equal(e.CreatedAt) {
		t.Errorf("got %+v; want the fields Envelope wrote", got)
	}
	if string(got.Data) != `{"value":20}` {
		t.Errorf("data = %s; want the payload unchanged", got.Data)
	}
}

func TestParseEnvelopeWithoutSequence(t *testing.T) {
	value := []byte(`{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X",` +
		`"occurred_at":"2026-12-27T19:33:29Z","data":{}}`)

	got, err := ParseEnvelope(value)
	if err != nil {
		t.Fatalf("ParseEnvelope: %v; events published before sequences existed must still be readable", err)
	}
	if got.Sequence != 0 {
		t.Fatalf("sequence = %d; want 0, so the event counts as older than any sequenced one", got.Sequence)
	}
}

func TestParseEnvelopeIgnoresUnknownFields(t *testing.T) {
	value := []byte(`{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X",` +
		`"occurred_at":"2026-12-27T19:33:29Z","data":{},"schema_version":2}`)

	if _, err := ParseEnvelope(value); err != nil {
		t.Fatalf("ParseEnvelope: %v; a field added later must not break older consumers", err)
	}
}

func TestParseEnvelopeRejectsIncompleteEnvelopes(t *testing.T) {
	cases := map[string]string{
		"not json":      `not json`,
		"bad event id":  `{"event_id":"42","event_type":"X","occurred_at":"2026-12-27T19:33:29Z","data":{}}`,
		"no event type": `{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","occurred_at":"2026-12-27T19:33:29Z","data":{}}`,
		"no time":       `{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X","data":{}}`,
		"no data":       `{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X","occurred_at":"2026-12-27T19:33:29Z"}`,
		"null data":     `{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X","occurred_at":"2026-12-27T19:33:29Z","data":null}`,
		"negative sequence": `{"event_id":"f88c11ee-7c7d-4d02-8e31-abf949e74d53","event_type":"X","sequence":-1,` +
			`"occurred_at":"2026-12-27T19:33:29Z","data":{}}`,
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseEnvelope([]byte(value)); err == nil {
				t.Fatal("ParseEnvelope succeeded; want an error")
			}
		})
	}
}
