package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBearerToken(t *testing.T) {
	cases := []struct {
		header    string
		wantToken string
		wantOK    bool
	}{
		{"Bearer abc123", "abc123", true},
		{"bearer abc123", "abc123", true},
		{"Bearer   abc123  ", "abc123", true},
		{"", "", false},
		{"Bearer", "", false},
		{"Bearer ", "", false},
		{"Basic abc123", "", false},
		{"abc123", "", false},
	}

	for _, tc := range cases {
		r := httptest.NewRequest(http.MethodGet, "/me", nil)
		if tc.header != "" {
			r.Header.Set("Authorization", tc.header)
		}

		token, ok := bearerToken(r)
		if token != tc.wantToken || ok != tc.wantOK {
			t.Errorf("bearerToken(%q) = %q, %v; want %q, %v", tc.header, token, ok, tc.wantToken, tc.wantOK)
		}
	}
}

func TestRequireAuthRejectsMissingToken(t *testing.T) {
	h := &Handler{}
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true })

	rec := httptest.NewRecorder()
	h.RequireAuth(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))

	if reached {
		t.Fatal("protected handler ran without a token")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("missing WWW-Authenticate: Bearer header")
	}
}
