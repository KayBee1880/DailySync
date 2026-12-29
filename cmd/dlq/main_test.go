package main

import (
	"strings"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"dailysync/internal/analytics"
	"dailysync/internal/notifications"
	"dailysync/internal/platform/kafka"
)

func TestParseArgs(t *testing.T) {
	cmd, err := parseArgs([]string{"replay", "-consumer", "notifications"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if cmd.name != "replay" || cmd.consumer != "notifications" || cmd.topic != notifications.DeadLetterTopic {
		t.Fatalf("command = %+v; want replay of %s", cmd, notifications.DeadLetterTopic)
	}

	cmd, err = parseArgs([]string{"list", "-consumer=analytics"})
	if err != nil || cmd.topic != analytics.DeadLetterTopic {
		t.Fatalf("command = %+v, err = %v; want list of %s", cmd, err, analytics.DeadLetterTopic)
	}
}

func TestParseArgsRejectsBadInput(t *testing.T) {
	cases := map[string][]string{
		"no command":       nil,
		"unknown command":  {"purge", "-consumer", "analytics"},
		"no consumer":      {"list"},
		"unknown consumer": {"list", "-consumer", "billing"},
		"unknown flag":     {"list", "-group", "x"},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseArgs(args); err == nil || !strings.Contains(err.Error(), "usage:") {
				t.Fatalf("err = %v; want an error that shows the usage", err)
			}
		})
	}
}

func TestDescribe(t *testing.T) {
	r := &kgo.Record{Offset: 3, Headers: []kgo.RecordHeader{
		{Key: "event_id", Value: []byte("e1")},
		{Key: "event_type", Value: []byte("EntryLogged")},
		{Key: kafka.HeaderSourceTopic, Value: []byte("dailysync.entries")},
		{Key: kafka.HeaderSourcePartition, Value: []byte("1")},
		{Key: kafka.HeaderSourceOffset, Value: []byte("12")},
		{Key: kafka.HeaderReason, Value: []byte(kafka.ReasonRetriesExhausted)},
		{Key: kafka.HeaderError, Value: []byte("boom")},
		{Key: kafka.HeaderAttempts, Value: []byte("5")},
		{Key: kafka.HeaderFailedAt, Value: []byte("2026-12-28T15:04:05Z")},
	}}

	want := "#3  replayed  2026-12-28T15:04:05Z  retries_exhausted after 5 attempt(s)\n" +
		"    EntryLogged e1  from dailysync.entries/1 offset 12\n" +
		"    boom\n"
	if got := describe(r, true); got != want {
		t.Fatalf("describe =\n%s\nwant\n%s", got, want)
	}
}

func TestEventLabelWithoutHeaders(t *testing.T) {
	if got := eventLabel(&kgo.Record{}); got != "(no event headers)" {
		t.Fatalf("eventLabel = %q; want a placeholder for a record produced without headers", got)
	}
}
