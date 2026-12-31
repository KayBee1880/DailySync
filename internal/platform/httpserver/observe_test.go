package httpserver

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"dailysync/internal/platform/logging"
)

func newObserved(t *testing.T) (http.Handler, *Metrics, *bytes.Buffer) {
	t.Helper()

	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(logging.New(&logs, "text", "api"))
	t.Cleanup(func() { slog.SetDefault(previous) })

	mux := http.NewServeMux()
	mux.HandleFunc("GET /habits/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := logging.RequestID(r.Context()); !ok || id == "" {
			t.Error("handler context has no request ID")
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("GET /plain", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	m := NewMetrics(prometheus.NewRegistry())
	return observe(mux, m), m, &logs
}

func TestObserveLabelsByRoutePatternNotPath(t *testing.T) {
	h, m, _ := newObserved(t)

	for _, id := range []string{"a", "b", "c"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/habits/"+id, nil))
	}

	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET /habits/{id}", "201")); got != 3 {
		t.Fatalf("requests for the pattern = %v; want 3", got)
	}
	if n := testutil.CollectAndCount(m.requests); n != 1 {
		t.Fatalf("series = %d; want 1, one per route and status, not per ID", n)
	}
}

func TestObserveRecordsImplicit200AndUnmatched(t *testing.T) {
	h, m, _ := newObserved(t)

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/plain", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope/123", nil))

	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET /plain", "200")); got != 1 {
		t.Fatalf("plain = %v; want 1 with status 200", got)
	}
	if got := testutil.ToFloat64(m.requests.WithLabelValues(unmatchedRoute, "404")); got != 1 {
		t.Fatalf("unmatched = %v; want 1 with status 404", got)
	}
	if n := testutil.CollectAndCount(m.duration); n != 2 {
		t.Fatalf("duration series = %d; want 2", n)
	}
}

func TestObserveKeepsAValidRequestID(t *testing.T) {
	h, _, logs := newObserved(t)

	req := httptest.NewRequest(http.MethodGet, "/habits/a", nil)
	req.Header.Set(requestIDHeader, "client-id_1.2")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get(requestIDHeader); got != "client-id_1.2" {
		t.Fatalf("response request ID = %q; want the client's", got)
	}
	line := logs.String()
	for _, want := range []string{"request_id=client-id_1.2", `route="GET /habits/{id}"`, "path=/habits/a", "status=201", "service=api"} {
		if !strings.Contains(line, want) {
			t.Fatalf("log line %q has no %s", line, want)
		}
	}
}

func TestObserveReplacesAMissingOrUnsafeRequestID(t *testing.T) {
	for name, given := range map[string]string{
		"missing":  "",
		"too long": strings.Repeat("a", maxRequestIDLength+1),
		"spaces":   "two words",
		"newline":  "id\nlevel=ERROR",
	} {
		t.Run(name, func(t *testing.T) {
			h, _, _ := newObserved(t)

			req := httptest.NewRequest(http.MethodGet, "/plain", nil)
			if given != "" {
				req.Header.Set(requestIDHeader, given)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(requestIDHeader)
			if got == "" || got == given || !validRequestID(got) {
				t.Fatalf("request ID = %q; want a fresh, valid one", got)
			}
		})
	}
}
