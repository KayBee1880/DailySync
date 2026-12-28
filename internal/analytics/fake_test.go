package analytics

import (
	"context"
	"testing"
	"time"

	"dailysync/internal/lifestyle"
)

const (
	someUserID  = "11111111-1111-1111-1111-111111111111"
	someHabitID = "22222222-2222-2222-2222-222222222222"
)

type fakeHabits struct {
	habit lifestyle.Habit
	err   error
	calls int
}

func (f *fakeHabits) GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error) {
	f.calls++
	if f.err != nil {
		return lifestyle.Habit{}, f.err
	}

	return f.habit, nil
}

func date(t *testing.T, s string) time.Time {
	t.Helper()

	d, err := time.Parse(dateLayout, s)
	if err != nil {
		t.Fatalf("bad test date %q: %v", s, err)
	}

	return d
}
