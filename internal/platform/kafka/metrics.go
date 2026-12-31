package kafka

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"dailysync/internal/platform/metrics"
)

type ConsumerMetrics struct {
	handleSeconds *prometheus.HistogramVec
	retries       *prometheus.CounterVec
	outageWaits   *prometheus.CounterVec
	deadLetters   *prometheus.CounterVec
	fetchErrors   *prometheus.CounterVec
	commitErrors  *prometheus.CounterVec
}

func NewConsumerMetrics(reg prometheus.Registerer) *ConsumerMetrics {
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Subsystem: "consumer",
			Name:      name,
			Help:      help,
		}, labels)
	}

	m := &ConsumerMetrics{
		handleSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metrics.Namespace,
			Subsystem: "consumer",
			Name:      "handle_seconds",
			Help:      "Time for one call of the event handler, successful or not.",
			Buckets:   []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{"group"}),
		retries:      counter("retries_total", "Failed handler attempts that will be retried.", "group"),
		outageWaits:  counter("outage_waits_total", "Waits for a dependency to come back, not counted as attempts.", "group"),
		deadLetters:  counter("dead_letters_total", "Events sent to the dead-letter topic, by reason.", "group", "reason"),
		fetchErrors:  counter("fetch_errors_total", "Errors fetching records from Kafka.", "group"),
		commitErrors: counter("commit_errors_total", "Errors committing offsets to Kafka.", "group"),
	}
	reg.MustRegister(m.handleSeconds, m.retries, m.outageWaits, m.deadLetters, m.fetchErrors, m.commitErrors)

	return m
}

func (m *ConsumerMetrics) start(group string) {
	if m == nil {
		return
	}

	m.handleSeconds.WithLabelValues(group)
	m.retries.WithLabelValues(group)
	m.outageWaits.WithLabelValues(group)
	m.fetchErrors.WithLabelValues(group)
	m.commitErrors.WithLabelValues(group)
	for _, reason := range []string{ReasonPermanent, ReasonRetriesExhausted} {
		m.deadLetters.WithLabelValues(group, reason)
	}
}

func (m *ConsumerMetrics) handled(group string, d time.Duration) {
	if m != nil {
		m.handleSeconds.WithLabelValues(group).Observe(d.Seconds())
	}
}

func (m *ConsumerMetrics) retry(group string) {
	if m != nil {
		m.retries.WithLabelValues(group).Inc()
	}
}

func (m *ConsumerMetrics) outageWait(group string) {
	if m != nil {
		m.outageWaits.WithLabelValues(group).Inc()
	}
}

func (m *ConsumerMetrics) deadLetter(group, reason string) {
	if m != nil {
		m.deadLetters.WithLabelValues(group, reason).Inc()
	}
}

func (m *ConsumerMetrics) fetchError(group string) {
	if m != nil {
		m.fetchErrors.WithLabelValues(group).Inc()
	}
}

func (m *ConsumerMetrics) commitError(group string) {
	if m != nil {
		m.commitErrors.WithLabelValues(group).Inc()
	}
}
