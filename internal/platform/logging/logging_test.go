package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONFormatAddsServiceAndRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "json", "api")

	logger.InfoContext(WithRequestID(context.Background(), "req-1"), "request", "status", 200)

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON object: %v\n%s", err, buf.String())
	}
	if line["service"] != "api" || line["request_id"] != "req-1" || line["msg"] != "request" || line["status"] != float64(200) {
		t.Fatalf("line = %v", line)
	}
}

func TestRequestIDOnlyWhenPresent(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "text", "relay").InfoContext(context.Background(), "published events")

	if strings.Contains(buf.String(), "request_id") {
		t.Fatalf("line = %q; a log line outside a request has no request_id", buf.String())
	}
	if !strings.Contains(buf.String(), "service=relay") {
		t.Fatalf("line = %q; want service=relay", buf.String())
	}
}

func TestRequestIDSurvivesWith(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "text", "api").With("route", "GET /me")

	logger.InfoContext(WithRequestID(context.Background(), "req-2"), "request")

	if !strings.Contains(buf.String(), "request_id=req-2") || !strings.Contains(buf.String(), "route=") {
		t.Fatalf("line = %q", buf.String())
	}
}

func TestUnknownFormatFallsBackToText(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "yaml", "api").Info("hello")

	if strings.HasPrefix(buf.String(), "{") || !strings.Contains(buf.String(), "msg=hello") {
		t.Fatalf("line = %q; want text", buf.String())
	}
}

func TestEmptyRequestIDIsIgnored(t *testing.T) {
	if _, ok := RequestID(WithRequestID(context.Background(), "")); ok {
		t.Fatal("an empty request ID must not count as present")
	}
}
