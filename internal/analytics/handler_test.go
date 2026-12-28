package analytics

import (
	"encoding/json"
	"errors"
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
		{"validation", &ValidationError{Message: "from is required"}, http.StatusBadRequest},
		{"not found", ErrNotFound, http.StatusNotFound},
		{"unexpected", errors.New("connection refused"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, httptest.NewRequest(http.MethodGet, "/habits/x/weekly", nil), tc.err)

			if rec.Code != tc.want {
				t.Fatalf("status = %d; want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestGetWeeklyRequiresAuthenticatedUser(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Handler{}).GetWeekly(rec, httptest.NewRequest(http.MethodGet, "/habits/x/weekly", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401 when no user is in the request context", rec.Code)
	}
}

func TestWeeklyResponseShape(t *testing.T) {
	average := "17.33"
	resp := toWeeklyResponse(WeeklySummary{
		HabitID: someHabitID,
		From:    date(t, "2026-12-21"),
		To:      date(t, "2027-01-03"),
		Weeks: []Week{
			{Start: date(t, "2026-12-21"), DaysLogged: 3, Total: "52.00", Average: &average},
			{Start: date(t, "2026-12-28"), Total: "0"},
		},
	})

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	want := `{"habit_id":"` + someHabitID + `","from":"2026-12-21","to":"2027-01-03","weeks":[` +
		`{"week_start":"2026-12-21","days_logged":3,"total":52,"average":17.33},` +
		`{"week_start":"2026-12-28","days_logged":0,"total":0,"average":null}]}`
	if string(raw) != want {
		t.Fatalf("body =\n%s\nwant\n%s", raw, want)
	}
}
