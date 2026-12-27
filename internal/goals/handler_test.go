package goals

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteErrorStatusCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"validation", &ValidationError{Message: "target is required"}, http.StatusBadRequest},
		{"not found", ErrNotFound, http.StatusNotFound},
		{"wrapped not found", fmt.Errorf("context: %w", ErrNotFound), http.StatusNotFound},
		{"unexpected", errors.New("connection refused"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, httptest.NewRequest(http.MethodGet, "/habits/x/goal", nil), tc.err)

			if rec.Code != tc.want {
				t.Fatalf("status = %d; want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestWriteErrorHidesInternalDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, httptest.NewRequest(http.MethodGet, "/habits/x/goal", nil), errors.New(`relation "goals" does not exist`))

	if body := rec.Body.String(); body != "{\"error\":\"internal server error\"}\n" {
		t.Fatalf("body = %q; internal error text must not reach the client", body)
	}
}

func TestHandlersRequireAuthenticatedUser(t *testing.T) {
	h := &Handler{}
	handlers := map[string]http.HandlerFunc{
		"put goal":    h.PutGoal,
		"get goal":    h.GetGoal,
		"delete goal": h.DeleteGoal,
		"get streak":  h.GetStreak,
	}

	for name, handle := range handlers {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handle(rec, httptest.NewRequest(http.MethodGet, "/habits/x/goal", nil))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d; want 401 when no user is in the request context", rec.Code)
			}
		})
	}
}
