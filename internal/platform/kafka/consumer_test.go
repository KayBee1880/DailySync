package kafka

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"dailysync/internal/platform/failure"
)

var failedAt = time.Date(2026, time.December, 28, 15, 4, 5, 0, time.UTC)

type harness struct {
	p           *processor
	waits       []time.Duration
	deadLetters []*kgo.Record
	produceErrs []error
	healthErrs  []error
	healthCalls int
}

func newHarness() *harness {
	h := &harness{}
	h.p = &processor{
		group:           "dailysync-analytics",
		deadLetterTopic: "dailysync.analytics.dlq",
		maxAttempts:     5,
		health: func(context.Context) error {
			h.healthCalls++
			if len(h.healthErrs) == 0 {
				return nil
			}
			err := h.healthErrs[0]
			h.healthErrs = h.healthErrs[1:]
			return err
		},
		backoff: func(n int) time.Duration { return backoff(n, noJitter) },
		wait: func(ctx context.Context, d time.Duration) bool {
			h.waits = append(h.waits, d)
			return ctx.Err() == nil
		},
		produce: func(_ context.Context, r *kgo.Record) error {
			if len(h.produceErrs) > 0 {
				err := h.produceErrs[0]
				h.produceErrs = h.produceErrs[1:]
				return err
			}
			h.deadLetters = append(h.deadLetters, r)
			return nil
		},
		now: func() time.Time { return failedAt },
	}
	return h
}

func noJitter(time.Duration) time.Duration { return 0 }

func source() *kgo.Record {
	return &kgo.Record{
		Topic: "dailysync.entries", Partition: 1, Offset: 42,
		Key: []byte("user-1"), Value: []byte(`{"event_id":"e"}`),
		Headers: []kgo.RecordHeader{{Key: "event_id", Value: []byte("e")}, {Key: "event_type", Value: []byte("EntryLogged")}},
	}
}

func failing(calls *int, failures int, err error) Handler {
	return func(context.Context, []byte) error {
		*calls++
		if failures < 0 || *calls <= failures {
			return err
		}
		return nil
	}
}

func TestPermanentFailureGoesStraightToTheDeadLetterTopic(t *testing.T) {
	h := newHarness()
	calls := 0

	ok := h.p.handle(context.Background(), source(), failing(&calls, -1, failure.Permanent(errors.New("date is not YYYY-MM-DD"))))

	if !ok || calls != 1 || len(h.waits) != 0 {
		t.Fatalf("ok = %v, calls = %d, waits = %v; want one call, no retries, and the record finished", ok, calls, h.waits)
	}
	if len(h.deadLetters) != 1 {
		t.Fatalf("dead letters = %d; want 1", len(h.deadLetters))
	}
	if got := Header(h.deadLetters[0], HeaderReason); got != ReasonPermanent {
		t.Fatalf("reason = %q; want %q", got, ReasonPermanent)
	}
	if got := Header(h.deadLetters[0], HeaderAttempts); got != "1" {
		t.Fatalf("attempts = %q; want 1", got)
	}
}

func TestTransientFailureIsDeadLetteredAfterMaxAttempts(t *testing.T) {
	h := newHarness()
	calls := 0

	ok := h.p.handle(context.Background(), source(), failing(&calls, -1, errors.New("trigger raised an exception")))

	if !ok || calls != 5 {
		t.Fatalf("ok = %v, calls = %d; want 5 attempts, then the record finished", ok, calls)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	if len(h.waits) != len(want) {
		t.Fatalf("waits = %v; want %v", h.waits, want)
	}
	for i := range want {
		if h.waits[i] != want[i] {
			t.Fatalf("waits = %v; want %v", h.waits, want)
		}
	}
	if len(h.deadLetters) != 1 || Header(h.deadLetters[0], HeaderReason) != ReasonRetriesExhausted || Header(h.deadLetters[0], HeaderAttempts) != "5" {
		t.Fatalf("dead letters = %d; want one with reason %q after 5 attempts", len(h.deadLetters), ReasonRetriesExhausted)
	}
}

func TestRecoveringBeforeAttemptsRunOutIsNotDeadLettered(t *testing.T) {
	h := newHarness()
	calls := 0

	ok := h.p.handle(context.Background(), source(), failing(&calls, 2, errors.New("serialization failure")))

	if !ok || calls != 3 || len(h.deadLetters) != 0 {
		t.Fatalf("ok = %v, calls = %d, dead letters = %d; want success on the third call and nothing dead-lettered", ok, calls, len(h.deadLetters))
	}
}

func TestAnOutageDoesNotUseUpAttempts(t *testing.T) {
	h := newHarness()
	down := errors.New("connection refused")
	for range 8 {
		h.healthErrs = append(h.healthErrs, down)
	}
	calls := 0

	ok := h.p.handle(context.Background(), source(), failing(&calls, 10, down))

	if !ok || calls != 11 {
		t.Fatalf("ok = %v, calls = %d; want the record to succeed once the database is back", ok, calls)
	}
	if len(h.deadLetters) != 0 {
		t.Fatalf("dead letters = %d; an outage must never send events to the dead-letter topic", len(h.deadLetters))
	}
	if longest := h.waits[7]; longest != maxBackoff {
		t.Fatalf("eighth outage wait = %s; want backoff capped at %s", longest, maxBackoff)
	}
}

func TestAttemptsCountOnlyWhileTheDependencyIsHealthy(t *testing.T) {
	h := newHarness()
	h.healthErrs = []error{errors.New("down"), errors.New("down"), errors.New("down")}
	calls := 0

	h.p.handle(context.Background(), source(), failing(&calls, -1, errors.New("bug")))

	if calls != 8 || len(h.deadLetters) != 1 || Header(h.deadLetters[0], HeaderAttempts) != "5" {
		t.Fatalf("calls = %d, dead letters = %d; want 3 uncounted calls plus 5 counted ones, then one dead letter", calls, len(h.deadLetters))
	}
}

func TestAFailedDeadLetterWriteIsRetried(t *testing.T) {
	h := newHarness()
	h.produceErrs = []error{errors.New("broker unavailable"), errors.New("broker unavailable")}
	calls := 0

	ok := h.p.handle(context.Background(), source(), failing(&calls, -1, failure.Permanent(errors.New("bad"))))

	if !ok || len(h.deadLetters) != 1 || len(h.waits) != 2 {
		t.Fatalf("ok = %v, dead letters = %d, waits = %v; want two retried writes, then one dead letter", ok, len(h.deadLetters), h.waits)
	}
}

func TestShutdownWhileDeadLetteringLeavesTheRecordUncommitted(t *testing.T) {
	h := newHarness()
	ctx, cancel := context.WithCancel(context.Background())
	h.p.produce = func(context.Context, *kgo.Record) error {
		cancel()
		return context.Canceled
	}

	ok := h.p.handle(ctx, source(), func(context.Context, []byte) error { return failure.Permanent(errors.New("bad")) })

	if ok {
		t.Fatal("handle reported the record finished; it was neither handled nor dead-lettered, so it must not be committed")
	}
}

func TestShutdownDuringABackoffStops(t *testing.T) {
	h := newHarness()
	ctx, cancel := context.WithCancel(context.Background())
	h.p.wait = func(context.Context, time.Duration) bool {
		cancel()
		return false
	}
	calls := 0

	ok := h.p.handle(ctx, source(), failing(&calls, -1, errors.New("bug")))

	if ok || calls != 1 || len(h.deadLetters) != 0 {
		t.Fatalf("ok = %v, calls = %d, dead letters = %d; want a stop after the first failure with nothing dead-lettered", ok, calls, len(h.deadLetters))
	}
}

func TestAnErrorCausedByShutdownIsNotRetriedOrDeadLettered(t *testing.T) {
	h := newHarness()
	ctx, cancel := context.WithCancel(context.Background())

	ok := h.p.handle(ctx, source(), func(context.Context, []byte) error {
		cancel()
		return context.Canceled
	})

	if ok || h.healthCalls != 0 || len(h.waits) != 0 || len(h.deadLetters) != 0 {
		t.Fatalf("ok = %v, health calls = %d, waits = %d, dead letters = %d; want an immediate stop", ok, h.healthCalls, len(h.waits), len(h.deadLetters))
	}
}

func TestBackoffDoublesUpToTheCap(t *testing.T) {
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30}
	for n, w := range want {
		if got := backoff(n, noJitter); got != w*time.Second {
			t.Fatalf("backoff(%d) = %s; want %s", n, got, w*time.Second)
		}
	}
	if got := backoff(1000, noJitter); got != maxBackoff {
		t.Fatalf("backoff(1000) = %s; want the cap, %s", got, maxBackoff)
	}

	most := func(limit time.Duration) time.Duration { return limit }
	if got := backoff(1, most); got != 2*time.Second+400*time.Millisecond {
		t.Fatalf("backoff(1) with full jitter = %s; want at most 20%% added", got)
	}
}

func TestRandomJitterStaysBelowItsLimit(t *testing.T) {
	if randomJitter(0) != 0 {
		t.Fatal("randomJitter(0) != 0")
	}
	for range 100 {
		if j := randomJitter(time.Second); j < 0 || j >= time.Second {
			t.Fatalf("randomJitter = %s; want [0, 1s)", j)
		}
	}
}

func TestNewConsumerNeedsADeadLetterTopic(t *testing.T) {
	if _, err := NewConsumer(ConsumerConfig{Brokers: []string{"localhost:9092"}, Group: "g", Topic: "t"}); err == nil {
		t.Fatal("NewConsumer succeeded; want an error when no dead-letter topic is given")
	}
}
