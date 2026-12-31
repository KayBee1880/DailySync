package kafka

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"dailysync/internal/platform/failure"
)

const group = "dailysync-analytics"

func withMetrics(h *harness) *ConsumerMetrics {
	m := NewConsumerMetrics(prometheus.NewRegistry())
	h.p.metrics = m
	return m
}

func TestMetricsCountRetriesThenTheDeadLetter(t *testing.T) {
	h := newHarness()
	m := withMetrics(h)
	calls := 0

	h.p.handle(context.Background(), source(), failing(&calls, -1, errors.New("trigger raised an exception")))

	if got := testutil.ToFloat64(m.retries.WithLabelValues(group)); got != 4 {
		t.Fatalf("retries = %v; want 4, every failed attempt but the last", got)
	}
	if got := testutil.ToFloat64(m.deadLetters.WithLabelValues(group, ReasonRetriesExhausted)); got != 1 {
		t.Fatalf("dead letters = %v; want 1", got)
	}
	if got := testutil.CollectAndCount(m.handleSeconds); got != 1 {
		t.Fatalf("handle histogram series = %d; want 1", got)
	}
}

func TestMetricsCountAPermanentFailureWithoutRetries(t *testing.T) {
	h := newHarness()
	m := withMetrics(h)
	calls := 0

	h.p.handle(context.Background(), source(), failing(&calls, -1, failure.Permanent(errors.New("bad date"))))

	if got := testutil.ToFloat64(m.retries.WithLabelValues(group)); got != 0 {
		t.Fatalf("retries = %v; want 0", got)
	}
	if got := testutil.ToFloat64(m.deadLetters.WithLabelValues(group, ReasonPermanent)); got != 1 {
		t.Fatalf("permanent dead letters = %v; want 1", got)
	}
}

func TestMetricsCountOutageWaitsApartFromRetries(t *testing.T) {
	h := newHarness()
	m := withMetrics(h)
	h.healthErrs = []error{errors.New("connection refused"), errors.New("connection refused")}
	calls := 0

	h.p.handle(context.Background(), source(), failing(&calls, 2, errors.New("connection refused")))

	if got := testutil.ToFloat64(m.outageWaits.WithLabelValues(group)); got != 2 {
		t.Fatalf("outage waits = %v; want 2", got)
	}
	if got := testutil.ToFloat64(m.retries.WithLabelValues(group)); got != 0 {
		t.Fatalf("retries = %v; want 0, an outage isn't an attempt", got)
	}
	if got := testutil.CollectAndCount(m.deadLetters); got != 0 {
		t.Fatalf("dead letter series = %d; want none", got)
	}
}

func TestStartCreatesEveryGroupSeriesAtZero(t *testing.T) {
	m := NewConsumerMetrics(prometheus.NewRegistry())
	m.start(group)

	for name, c := range map[string]prometheus.Collector{
		"retries": m.retries, "outage waits": m.outageWaits, "fetch errors": m.fetchErrors,
		"commit errors": m.commitErrors, "handle time": m.handleSeconds,
	} {
		if n := testutil.CollectAndCount(c); n != 1 {
			t.Errorf("%s series = %d; want 1", name, n)
		}
	}
	for _, reason := range []string{ReasonPermanent, ReasonRetriesExhausted} {
		if got := testutil.ToFloat64(m.deadLetters.WithLabelValues(group, reason)); got != 0 {
			t.Errorf("dead letters %s = %v; want 0", reason, got)
		}
	}
	if n := testutil.CollectAndCount(m.deadLetters); n != 2 {
		t.Errorf("dead letter series = %d; want one per reason", n)
	}
}
