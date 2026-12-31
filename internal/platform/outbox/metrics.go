package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"dailysync/internal/platform/metrics"
)

const backlogTimeout = 2 * time.Second

type RelayMetrics struct {
	published prometheus.Counter
	errors    prometheus.Counter
}

func NewRelayMetrics(reg prometheus.Registerer) *RelayMetrics {
	m := &RelayMetrics{
		published: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Subsystem: "outbox",
			Name:      "published_total",
			Help:      "Outbox events published to Kafka and marked sent.",
		}),
		errors: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Subsystem: "outbox",
			Name:      "publish_errors_total",
			Help:      "Relay batches that failed; their events stay unpublished and are retried.",
		}),
	}
	reg.MustRegister(m.published, m.errors)

	return m
}

func (m *RelayMetrics) batch(published int, err error) {
	if m == nil {
		return
	}
	if err != nil {
		m.errors.Inc()
		return
	}

	m.published.Add(float64(published))
}

type backlogCollector struct {
	pool      *pgxpool.Pool
	count     *prometheus.Desc
	oldestAge *prometheus.Desc
}

func NewBacklogCollector(pool *pgxpool.Pool) prometheus.Collector {
	return &backlogCollector{
		pool: pool,
		count: prometheus.NewDesc(prometheus.BuildFQName(metrics.Namespace, "outbox", "unpublished_events"),
			"Outbox events not yet published, read when scraped.", nil, nil),
		oldestAge: prometheus.NewDesc(prometheus.BuildFQName(metrics.Namespace, "outbox", "oldest_unpublished_age_seconds"),
			"Age of the oldest unpublished outbox event, 0 when there are none.", nil, nil),
	}
}

func (c *backlogCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.count
	ch <- c.oldestAge
}

func (c *backlogCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), backlogTimeout)
	defer cancel()

	var count int64
	var age float64
	err := c.pool.QueryRow(ctx,
		`SELECT count(*), coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8
		 FROM outbox
		 WHERE published_at IS NULL`,
	).Scan(&count, &age)
	if err != nil {
		slog.Warn("outbox backlog not measured", "err", err)
		return
	}

	ch <- prometheus.MustNewConstMetric(c.count, prometheus.GaugeValue, float64(count))
	ch <- prometheus.MustNewConstMetric(c.oldestAge, prometheus.GaugeValue, age)
}
