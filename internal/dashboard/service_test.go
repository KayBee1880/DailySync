package dashboard

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"dailysync/internal/analytics"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
)

const userID = "11111111-1111-4111-8111-111111111111"

type fakeSources struct {
	habits     []lifestyle.Habit
	categories []lifestyle.Category
	streaks    map[string]goals.Streak
	periods    map[string]analytics.Periods
	unread     int

	parseErr  error
	listErr   error
	streakErr error

	streakHabits []lifestyle.Habit
	periodIDs    []string
	periodDay    time.Time
}

func (f *fakeSources) ListHabits(ctx context.Context, userID, categoryID string) ([]lifestyle.Habit, error) {
	return f.habits, f.listErr
}

func (f *fakeSources) ListCategories(ctx context.Context, userID string) ([]lifestyle.Category, error) {
	return f.categories, nil
}

func (f *fakeSources) ParseToday(raw string) (time.Time, error) {
	if f.parseErr != nil {
		return time.Time{}, f.parseErr
	}

	return time.Parse(dateLayout, raw)
}

func (f *fakeSources) StreaksOn(ctx context.Context, userID string, habits []lifestyle.Habit, day time.Time) (map[string]goals.Streak, error) {
	f.streakHabits = habits
	return f.streaks, f.streakErr
}

func (f *fakeSources) CurrentPeriods(ctx context.Context, userID string, habitIDs []string, day time.Time) (map[string]analytics.Periods, error) {
	f.periodIDs = habitIDs
	f.periodDay = day
	return f.periods, nil
}

func (f *fakeSources) UnreadCount(ctx context.Context, userID string) (int, error) {
	return f.unread, nil
}

func newService(f *fakeSources) *Service {
	return NewService(f, f, f, f)
}

func day(t *testing.T, raw string) time.Time {
	t.Helper()

	d, err := time.Parse(dateLayout, raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}

	return d
}

func TestGetTurnsBadTodayIntoValidationError(t *testing.T) {
	f := &fakeSources{parseErr: &goals.ValidationError{Message: "today must be a calendar date in YYYY-MM-DD format"}}

	_, err := newService(f).Get(context.Background(), userID, "yesterday")

	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError", err)
	}
	if verr.Message != "today must be a calendar date in YYYY-MM-DD format" {
		t.Fatalf("message = %q", verr.Message)
	}
}

func TestGetPassesOtherErrorsThrough(t *testing.T) {
	boom := errors.New("connection refused")

	for name, f := range map[string]*fakeSources{
		"list habits": {listErr: boom},
		"streaks":     {streakErr: boom},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newService(f).Get(context.Background(), userID, "2026-12-29")
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v; want %v", err, boom)
			}
			var verr *ValidationError
			if errors.As(err, &verr) {
				t.Fatalf("err = %v; a database failure must not become a 400", err)
			}
		})
	}
}

func TestGetCombinesEverySourceInHabitOrder(t *testing.T) {
	habits := []lifestyle.Habit{
		{ID: "h-pushups", CategoryID: "c-fitness", Name: "Pushups", MetricKind: lifestyle.MetricCount},
		{ID: "h-read", CategoryID: "c-mind", Name: "Read", MetricKind: lifestyle.MetricDuration},
	}
	pushups := goals.Streak{HabitID: "h-pushups", Current: 4, DoneToday: true}
	week := analytics.Week{Start: day(t, "2026-12-28"), DaysLogged: 2, Total: "9.00"}

	f := &fakeSources{
		habits:     habits,
		categories: []lifestyle.Category{{ID: "c-mind", Name: "Mind"}, {ID: "c-fitness", Name: "Fitness"}},
		streaks:    map[string]goals.Streak{"h-pushups": pushups},
		periods:    map[string]analytics.Periods{"h-pushups": {Week: week}},
		unread:     2,
	}

	d, err := newService(f).Get(context.Background(), userID, "2026-12-29")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if !d.Today.Equal(day(t, "2026-12-29")) || d.UnreadNotifications != 2 {
		t.Fatalf("today = %v, unread = %d", d.Today, d.UnreadNotifications)
	}
	if !reflect.DeepEqual(f.streakHabits, habits) {
		t.Fatalf("streaks asked for %v; want every habit", f.streakHabits)
	}
	if !reflect.DeepEqual(f.periodIDs, []string{"h-pushups", "h-read"}) || !f.periodDay.Equal(d.Today) {
		t.Fatalf("periods asked for %v on %v", f.periodIDs, f.periodDay)
	}

	if len(d.Habits) != 2 {
		t.Fatalf("habits = %d; want 2", len(d.Habits))
	}
	first, second := d.Habits[0], d.Habits[1]
	if first.Habit.ID != "h-pushups" || first.Category.Name != "Fitness" || first.Streak != pushups || first.Periods.Week != week {
		t.Fatalf("first = %+v", first)
	}
	if second.Habit.ID != "h-read" || second.Category.Name != "Mind" || second.Streak.Current != 0 {
		t.Fatalf("second = %+v", second)
	}
}

func TestSummarizeKeepsHabitWhoseCategoryIsMissing(t *testing.T) {
	got := summarize([]lifestyle.Habit{{ID: "h-1", CategoryID: "c-gone"}}, nil, nil, nil)

	if len(got) != 1 || got[0].Category.ID != "c-gone" || got[0].Category.Name != "" {
		t.Fatalf("summaries = %+v", got)
	}
}

func TestGetWithNoHabits(t *testing.T) {
	d, err := newService(&fakeSources{}).Get(context.Background(), userID, "2026-12-29")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if d.Habits == nil || len(d.Habits) != 0 {
		t.Fatalf("habits = %#v; want an empty list so the JSON says []", d.Habits)
	}
}
