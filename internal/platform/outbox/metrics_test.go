package outbox

import (
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestRelayMetricsCountPublishedEventsAndFailedBatches(t *testing.T) {
	m := NewRelayMetrics(prometheus.NewRegistry())

	m.batch(100, nil)
	m.batch(3, nil)
	m.batch(0, nil)
	m.batch(0, errors.New("broker unreachable"))

	if got := testutil.ToFloat64(m.published); got != 103 {
		t.Fatalf("published = %v; want 103", got)
	}
	if got := testutil.ToFloat64(m.errors); got != 1 {
		t.Fatalf("errors = %v; want 1", got)
	}
}

func TestNilRelayMetricsIsANoOp(t *testing.T) {
	var m *RelayMetrics
	m.batch(5, nil)
	m.batch(0, errors.New("broker unreachable"))
}
