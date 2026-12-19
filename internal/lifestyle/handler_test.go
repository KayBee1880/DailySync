package lifestyle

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
		{"validation", &ValidationError{Message: "name is required"}, http.StatusBadRequest},
		{"not found", ErrNotFound, http.StatusNotFound},
		{"wrapped not found", fmt.Errorf("context: %w", ErrNotFound), http.StatusNotFound},
		{"duplicate name", ErrDuplicateName, http.StatusConflict},
		{"category in use", ErrCategoryInUse, http.StatusConflict},
		{"category not found", ErrCategoryNotFound, http.StatusBadRequest},
		{"unexpected", errors.New("connection refused"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, httptest.NewRequest(http.MethodGet, "/categories", nil), tc.err)

			if rec.Code != tc.want {
				t.Fatalf("status = %d; want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestWriteErrorHidesInternalDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, httptest.NewRequest(http.MethodGet, "/categories", nil), errors.New("pq: relation \"categories\" does not exist"))

	if body := rec.Body.String(); body != "{\"error\":\"internal server error\"}\n" {
		t.Fatalf("body = %q; internal error text must not reach the client", body)
	}
}

func TestHandlersRequireAuthenticatedUser(t *testing.T) {
	h := &Handler{}
	handlers := map[string]http.HandlerFunc{
		"create category": h.CreateCategory,
		"list categories": h.ListCategories,
		"rename category": h.RenameCategory,
		"delete category": h.DeleteCategory,
		"create habit":    h.CreateHabit,
		"list habits":     h.ListHabits,
		"get habit":       h.GetHabit,
		"update habit":    h.UpdateHabit,
		"delete habit":    h.DeleteHabit,
		"put entry":       h.PutEntry,
		"list entries":    h.ListHabitEntries,
		"day entries":     h.ListDayEntries,
		"delete entry":    h.DeleteEntry,
	}

	for name, handle := range handlers {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handle(rec, httptest.NewRequest(http.MethodGet, "/categories", nil))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d; want 401 when no user is in the request context", rec.Code)
			}
		})
	}
}
