package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestEventMetricsCountsByTypeAndOutcome(t *testing.T) {
	m := NewEventMetrics(prometheus.NewRegistry(), "analytics")

	m.Handled("EntryLogged", "applied")
	m.Handled("EntryLogged", "applied")
	m.Handled("EntryLogged", OutcomeDuplicate)

	if got := testutil.ToFloat64(m.handled.WithLabelValues("analytics", "EntryLogged", "applied")); got != 2 {
		t.Fatalf("applied = %v; want 2", got)
	}
	if got := testutil.ToFloat64(m.handled.WithLabelValues("analytics", "EntryLogged", OutcomeDuplicate)); got != 1 {
		t.Fatalf("duplicate = %v; want 1", got)
	}
}

func TestEventAgeIsTimeSinceTheWrite(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewEventMetrics(reg, "notifications")
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }

	m.Age(now.Add(-1500 * time.Millisecond))
	m.Age(now.Add(time.Second))
	m.Age(time.Time{})

	want := `
# HELP dailysync_event_age_seconds Time from the write that created an event to a consumer handling it for the first time.
# TYPE dailysync_event_age_seconds histogram
dailysync_event_age_seconds_bucket{consumer="notifications",le="0.05"} 1
dailysync_event_age_seconds_bucket{consumer="notifications",le="0.1"} 1
dailysync_event_age_seconds_bucket{consumer="notifications",le="0.25"} 1
dailysync_event_age_seconds_bucket{consumer="notifications",le="0.5"} 1
dailysync_event_age_seconds_bucket{consumer="notifications",le="1"} 1
dailysync_event_age_seconds_bucket{consumer="notifications",le="2"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="5"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="10"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="15"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="30"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="60"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="90"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="120"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="180"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="300"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="600"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="1800"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="3600"} 2
dailysync_event_age_seconds_bucket{consumer="notifications",le="+Inf"} 2
dailysync_event_age_seconds_sum{consumer="notifications"} 1.5
dailysync_event_age_seconds_count{consumer="notifications"} 2
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "dailysync_event_age_seconds"); err != nil {
		t.Fatal(err)
	}
}

func TestEventMetricsStartAtZero(t *testing.T) {
	m := NewEventMetrics(prometheus.NewRegistry(), "analytics")
	m.Expect("EntryLogged", "applied", OutcomeDuplicate)

	if n := testutil.CollectAndCount(m.age); n != 1 {
		t.Fatalf("age series before any event = %d; want 1, so the first events show up in rate()", n)
	}
	if n := testutil.CollectAndCount(m.handled); n != 2 {
		t.Fatalf("handled series = %d; want 2", n)
	}
	if got := testutil.ToFloat64(m.handled.WithLabelValues("analytics", "EntryLogged", "applied")); got != 0 {
		t.Fatalf("applied = %v; want 0", got)
	}
}

func TestNilEventMetricsIsANoOp(t *testing.T) {
	var m *EventMetrics

	m.Handled("EntryLogged", "applied")
	m.Age(time.Now())
}

func TestPoolCollectorReportsPoolSize(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none?pool_max_conns=7")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(NewPoolCollector(pool))

	if n, err := testutil.GatherAndCount(reg); err != nil || n != 7 {
		t.Fatalf("metrics = %d, err = %v; want 7", n, err)
	}
	want := "# HELP dailysync_db_pool_max_connections The most connections the pool will open.\n" +
		"# TYPE dailysync_db_pool_max_connections gauge\ndailysync_db_pool_max_connections 7\n"
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "dailysync_db_pool_max_connections"); err != nil {
		t.Fatal(err)
	}
}

func TestHandlerServesTheRegistry(t *testing.T) {
	reg := NewRegistry()
	NewEventMetrics(reg, "analytics").Handled("EntryLogged", "applied")

	rec := httptest.NewRecorder()
	Handler(reg).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	body := rec.Body.String()
	for _, want := range []string{`dailysync_events_handled_total{consumer="analytics",event_type="EntryLogged",outcome="applied"} 1`, "go_goroutines"} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output has no %q", want)
		}
	}
}
