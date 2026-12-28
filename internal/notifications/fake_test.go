package notifications

import (
	"context"
	"testing"
	"time"

	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
)

const (
	someUserID  = "11111111-1111-1111-1111-111111111111"
	someHabitID = "22222222-2222-2222-2222-222222222222"
)

type fakeStreaks struct {
	current int
	done    bool
	err     error
	days    []time.Time
}

func (f *fakeStreaks) StreakOn(ctx context.Context, userID, habitID string, day time.Time) (goals.Streak, error) {
	f.days = append(f.days, day)
	if f.err != nil {
		return goals.Streak{}, f.err
	}

	return goals.Streak{HabitID: habitID, Today: day, Current: f.current, DoneToday: f.done}, nil
}

type fakeHabits struct {
	name string
	err  error
}

func (f *fakeHabits) GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error) {
	if f.err != nil {
		return lifestyle.Habit{}, f.err
	}

	return lifestyle.Habit{ID: habitID, Name: f.name}, nil
}

func date(t *testing.T, s string) time.Time {
	t.Helper()

	d, err := time.Parse(dateLayout, s)
	if err != nil {
		t.Fatalf("bad test date %q: %v", s, err)
	}

	return d
}
