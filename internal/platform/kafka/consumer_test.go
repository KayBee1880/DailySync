package kafka

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryKeepsTryingUntilSuccess(t *testing.T) {
	calls, logged := 0, 0
	ok := retry(context.Background(), time.Millisecond, func(context.Context) error {
		calls++
		if calls < 3 {
			return errors.New("database unavailable")
		}
		return nil
	}, func(error) { logged++ })

	if !ok {
		t.Fatal("retry gave up; want it to keep trying until the handler succeeds")
	}
	if calls != 3 || logged != 2 {
		t.Fatalf("calls = %d, logged = %d; want 3 calls and 2 logged failures", calls, logged)
	}
}

func TestRetryStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	done := make(chan bool)

	go func() {
		done <- retry(ctx, time.Hour, func(context.Context) error {
			calls++
			return errors.New("database unavailable")
		}, func(error) { cancel() })
	}()

	select {
	case ok := <-done:
		if ok {
			t.Fatal("retry reported success after cancellation; the record must not be committed")
		}
		if calls != 1 {
			t.Fatalf("calls = %d; want 1 (no retry once canceled)", calls)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("retry kept waiting after cancellation; shutdown would hang")
	}
}

func TestRetryDoesNotRetryAnErrorCausedByShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	logged := 0

	ok := retry(ctx, time.Hour, func(context.Context) error {
		cancel()
		return context.Canceled
	}, func(error) { logged++ })

	if ok || logged != 0 {
		t.Fatalf("ok = %v, logged = %d; want false with nothing logged when the handler fails because of shutdown", ok, logged)
	}
}
