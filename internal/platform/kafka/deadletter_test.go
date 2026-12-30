package kafka

import (
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

func TestDeadLetterRecordKeepsTheOriginalAndDescribesTheFailure(t *testing.T) {
	src := source()
	src.Headers = append(src.Headers, kgo.RecordHeader{Key: HeaderReason, Value: []byte("stale")})

	dl := deadLetterRecord(src, "dailysync.analytics.dlq", "dailysync-analytics", ReasonRetriesExhausted, errors.New("boom"), 5, failedAt)

	if dl.Topic != "dailysync.analytics.dlq" || string(dl.Key) != "user-1" || string(dl.Value) != `{"event_id":"e"}` {
		t.Fatalf("dead letter = %s %q %q; want the dead-letter topic with the original key and value", dl.Topic, dl.Key, dl.Value)
	}

	want := map[string]string{
		"event_id":            "e",
		"event_type":          "EntryLogged",
		HeaderSourceTopic:     "dailysync.entries",
		HeaderSourcePartition: "1",
		HeaderSourceOffset:    "42",
		HeaderConsumerGroup:   "dailysync-analytics",
		HeaderReason:          ReasonRetriesExhausted,
		HeaderError:           "boom",
		HeaderAttempts:        "5",
		HeaderFailedAt:        "2026-12-28T15:04:05Z",
	}
	for k, v := range want {
		if got := Header(dl, k); got != v {
			t.Errorf("header %s = %q; want %q", k, got, v)
		}
	}
	if len(dl.Headers) != len(want) {
		t.Fatalf("headers = %d; want %d (a stale dlq.* header from an earlier failure must be dropped)", len(dl.Headers), len(want))
	}
}

func TestReplayRecordRestoresTheOriginal(t *testing.T) {
	dl := deadLetterRecord(source(), "dailysync.analytics.dlq", "dailysync-analytics", ReasonPermanent, errors.New("bad"), 1, failedAt)
	dl.Offset = 7

	r, err := ReplayRecord(dl)
	if err != nil {
		t.Fatalf("ReplayRecord: %v", err)
	}

	if r.Topic != "dailysync.entries" || string(r.Key) != "user-1" || string(r.Value) != `{"event_id":"e"}` {
		t.Fatalf("replay = %s %q %q; want the source topic with the original key and value", r.Topic, r.Key, r.Value)
	}
	if len(r.Headers) != 2 || Header(r, "event_id") != "e" || Header(r, HeaderReason) != "" {
		t.Fatalf("replay headers = %v; want only the original event_id and event_type", r.Headers)
	}
}

func TestReplayRecordNeedsASourceTopic(t *testing.T) {
	if _, err := ReplayRecord(&kgo.Record{Value: []byte("x")}); err == nil {
		t.Fatal("ReplayRecord succeeded; want an error for a record that isn't a dead letter")
	}
}

func TestHeaderOfAMissingKeyIsEmpty(t *testing.T) {
	if got := Header(source(), "missing"); got != "" {
		t.Fatalf("Header = %q; want empty", got)
	}
}
