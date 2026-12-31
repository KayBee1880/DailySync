package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	OutcomeIgnored   = "ignored"
	OutcomeDuplicate = "duplicate"
)

type EventMetrics struct {
	consumer string
	handled  *prometheus.CounterVec
	age      *prometheus.HistogramVec
	now      func() time.Time
}

func NewEventMetrics(reg prometheus.Registerer, consumer string) *EventMetrics {
	m := &EventMetrics{
		consumer: consumer,
		handled: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: Namespace,
			Name:      "events_handled_total",
			Help:      "Events a consumer finished with, by event type and outcome.",
		}, []string{"consumer", "event_type", "outcome"}),
		age: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: Namespace,
			Name:      "event_age_seconds",
			Help:      "Time from the write that created an event to a consumer handling it for the first time.",
			Buckets:   []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 90, 120, 180, 300, 600, 1800, 3600},
		}, []string{"consumer"}),
		now: time.Now,
	}
	reg.MustRegister(m.handled, m.age)
	m.age.WithLabelValues(consumer)

	return m
}

func (m *EventMetrics) Expect(eventType string, outcomes ...string) {
	if m == nil {
		return
	}

	for _, o := range outcomes {
		m.handled.WithLabelValues(m.consumer, eventType, o)
	}
}

func (m *EventMetrics) Handled(eventType, outcome string) {
	if m == nil {
		return
	}

	m.handled.WithLabelValues(m.consumer, eventType, outcome).Inc()
}

func (m *EventMetrics) Age(occurredAt time.Time) {
	if m == nil || occurredAt.IsZero() {
		return
	}

	m.age.WithLabelValues(m.consumer).Observe(max(m.now().Sub(occurredAt).Seconds(), 0))
}
