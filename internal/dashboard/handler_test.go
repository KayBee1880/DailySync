package dashboard

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"dailysync/internal/analytics"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
)

func TestGetRequiresAuthenticatedUser(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Handler{}).Get(rec, httptest.NewRequest(http.MethodGet, "/dashboard", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401 when no user is in the request context", rec.Code)
	}
}

func TestWriteErrorStatusCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"validation", &ValidationError{Message: "today query parameter is required"}, http.StatusBadRequest},
		{"unexpected", errors.New("connection refused"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, httptest.NewRequest(http.MethodGet, "/dashboard", nil), tc.err)

			if rec.Code != tc.want {
				t.Fatalf("status = %d; want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestDashboardResponseShape(t *testing.T) {
	unit := "reps"
	todayValue := "5.00"
	weekAverage := "4.50"
	monthAverage := "4.25"

	resp := toDashboardResponse(Dashboard{
		Today:               day(t, "2026-12-29"),
		UnreadNotifications: 2,
		Habits: []HabitSummary{
			{
				Habit:    lifestyle.Habit{ID: "h-pushups", Name: "Pushups", MetricKind: lifestyle.MetricCount, Unit: &unit},
				Category: lifestyle.Category{ID: "c-fitness", Name: "Fitness"},
				Streak: goals.Streak{
					Current: 4, DoneToday: true, TodayValue: &todayValue,
					Goal: &goals.Goal{Comparison: goals.AtLeast, Target: "5.00"},
				},
				Periods: analytics.Periods{
					Week:  analytics.Week{Start: day(t, "2026-12-28"), DaysLogged: 2, Total: "9.00", Average: &weekAverage},
					Month: analytics.Month{Start: day(t, "2026-12-01"), DaysLogged: 20, DaysMet: 17, Total: "85.00", Average: &monthAverage},
				},
			},
			{
				Habit:    lifestyle.Habit{ID: "h-read", Name: "Read", MetricKind: lifestyle.MetricDuration},
				Category: lifestyle.Category{ID: "c-mind", Name: "Mind"},
				Periods: analytics.Periods{
					Week:  analytics.Week{Start: day(t, "2026-12-28"), Total: "0"},
					Month: analytics.Month{Start: day(t, "2026-12-01"), Total: "0"},
				},
			},
		},
	})

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	want := `{"today":"2026-12-29","unread_notifications":2,"habits":[` +
		`{"id":"h-pushups","name":"Pushups","category":{"id":"c-fitness","name":"Fitness"},"metric_kind":"count","unit":"reps",` +
		`"today":{"value":5,"done":true},"goal":{"comparison":"at_least","target":5},"streak":{"current":4},` +
		`"week":{"week_start":"2026-12-28","days_logged":2,"total":9,"average":4.5},` +
		`"month":{"month":"2026-12","days_in_month":31,"days_so_far":29,"days_logged":20,"days_met":17,"total":85,"average":4.25}},` +
		`{"id":"h-read","name":"Read","category":{"id":"c-mind","name":"Mind"},"metric_kind":"duration","unit":null,` +
		`"today":{"value":null,"done":false},"goal":null,"streak":{"current":0},` +
		`"week":{"week_start":"2026-12-28","days_logged":0,"total":0,"average":null},` +
		`"month":{"month":"2026-12","days_in_month":31,"days_so_far":29,"days_logged":0,"days_met":0,"total":0,"average":null}}]}`
	if string(raw) != want {
		t.Fatalf("json =\n%s\nwant\n%s", raw, want)
	}
}

func TestEmptyDashboardHasEmptyHabitList(t *testing.T) {
	raw, err := json.Marshal(toDashboardResponse(Dashboard{Today: day(t, "2026-12-29")}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	want := `{"today":"2026-12-29","unread_notifications":0,"habits":[]}`
	if string(raw) != want {
		t.Fatalf("json = %s; want %s", raw, want)
	}
}
