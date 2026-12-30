package goals

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"dailysync/internal/lifestyle"
)

const (
	someUserID  = "11111111-1111-1111-1111-111111111111"
	someHabitID = "22222222-2222-2222-2222-222222222222"
)

var testToday = time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC)

type fakeHabits struct {
	habit        lifestyle.Habit
	err          error
	entries      []lifestyle.Entry
	getCalls     int
	entriesCalls int
}

func (f *fakeHabits) GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error) {
	f.getCalls++
	if f.err != nil {
		return lifestyle.Habit{}, f.err
	}

	return f.habit, nil
}

func (f *fakeHabits) RecentEntries(ctx context.Context, userID, habitID string, upTo time.Time, limit int) ([]lifestyle.Entry, error) {
	f.entriesCalls++

	var out []lifestyle.Entry
	for _, e := range f.entries {
		if e.Date.After(upTo) {
			continue
		}
		out = append(out, e)
		if len(out) == limit {
			break
		}
	}

	return out, nil
}

func (f *fakeHabits) RecentEntriesForHabits(ctx context.Context, userID string, habitIDs []string, upTo time.Time, limit int) (map[string][]lifestyle.Entry, error) {
	f.entriesCalls++

	out := make(map[string][]lifestyle.Entry)
	for _, id := range habitIDs {
		for _, e := range f.entries {
			if e.HabitID != id || e.Date.After(upTo) {
				continue
			}
			out[id] = append(out[id], e)
			if len(out[id]) == limit {
				break
			}
		}
	}

	return out, nil
}

type logged struct {
	daysAgo int
	value   string
}

func entriesFor(days ...logged) []lifestyle.Entry {
	entries := make([]lifestyle.Entry, 0, len(days))
	for _, d := range days {
		entries = append(entries, lifestyle.Entry{
			HabitID: someHabitID,
			Date:    testToday.AddDate(0, 0, -d.daysAgo),
			Value:   d.value,
		})
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Date.After(entries[j].Date) })
	return entries
}

func fixedClock(s string) func() time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}

	return func() time.Time { return t }
}

func assertErrKind(t *testing.T, err, want error) {
	t.Helper()

	if _, ok := want.(*ValidationError); ok {
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Fatalf("err = %v; want *ValidationError", err)
		}
		return
	}
	if !errors.Is(err, want) {
		t.Fatalf("err = %v; want %v", err, want)
	}
}
