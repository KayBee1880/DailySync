package goals

import (
	"context"
	"testing"

	"dailysync/internal/lifestyle"
)

func TestCountStreak(t *testing.T) {
	atLeast8 := &Goal{Comparison: AtLeast, Target: "8.00"}
	atMost0 := &Goal{Comparison: AtMost, Target: "0.00"}

	cases := []struct {
		name          string
		goal          *Goal
		entries       []lifestyle.Entry
		wantCurrent   int
		wantDoneToday bool
	}{
		{"nothing logged", nil, nil, 0, false},
		{"done today and yesterday, gap before", nil,
			entriesFor(logged{0, "1.00"}, logged{1, "1.00"}, logged{3, "1.00"}), 2, true},
		{"today not logged yet keeps yesterday's run", nil,
			entriesFor(logged{1, "1.00"}, logged{2, "1.00"}, logged{3, "1.00"}), 3, false},
		{"today logged but short of the goal", atLeast8,
			entriesFor(logged{0, "3.00"}, logged{1, "8.00"}, logged{2, "9.00"}), 2, false},
		{"missed yesterday", nil,
			entriesFor(logged{0, "1.00"}, logged{2, "1.00"}), 1, true},
		{"logged a zero yesterday", nil,
			entriesFor(logged{1, "0.00"}, logged{2, "1.00"}), 0, false},
		{"only old entries", nil,
			entriesFor(logged{5, "1.00"}), 0, false},
		{"at_most goal kept for two days", atMost0,
			entriesFor(logged{1, "0.00"}, logged{2, "0.00"}, logged{3, "2.00"}), 2, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{habits: &fakeHabits{entries: tc.entries}}

			got, err := svc.countStreak(context.Background(), someUserID, someHabitID, testToday, tc.goal)
			if err != nil {
				t.Fatalf("countStreak: %v", err)
			}
			if got.current != tc.wantCurrent || got.doneToday != tc.wantDoneToday {
				t.Fatalf("streak = %d, done today %v; want %d, %v", got.current, got.doneToday, tc.wantCurrent, tc.wantDoneToday)
			}
		})
	}
}

func TestCountStreakPagesThroughLongHistory(t *testing.T) {
	days := make([]logged, 1000)
	for i := range days {
		days[i] = logged{i, "1.00"}
	}
	habits := &fakeHabits{entries: entriesFor(days...)}
	svc := &Service{habits: habits}

	got, err := svc.countStreak(context.Background(), someUserID, someHabitID, testToday, nil)
	if err != nil {
		t.Fatalf("countStreak: %v", err)
	}
	if got.current != 1000 || !got.doneToday {
		t.Fatalf("streak = %d, done today %v; want 1000, true", got.current, got.doneToday)
	}
	if habits.entriesCalls != 3 {
		t.Fatalf("RecentEntries called %d times; want 3 pages of up to %d", habits.entriesCalls, streakPageSize)
	}
}

func TestCountStreakStopsReadingAtTheFirstBreak(t *testing.T) {
	days := []logged{{0, "1.00"}, {1, "1.00"}}
	for i := 3; i < 1000; i++ {
		days = append(days, logged{i, "1.00"})
	}
	habits := &fakeHabits{entries: entriesFor(days...)}
	svc := &Service{habits: habits}

	got, err := svc.countStreak(context.Background(), someUserID, someHabitID, testToday, nil)
	if err != nil {
		t.Fatalf("countStreak: %v", err)
	}
	if got.current != 2 {
		t.Fatalf("streak = %d; want 2", got.current)
	}
	if habits.entriesCalls != 1 {
		t.Fatalf("RecentEntries called %d times; the gap is on the first page, so one call is enough", habits.entriesCalls)
	}
}

func TestParseToday(t *testing.T) {
	svc := &Service{now: fixedClock("2026-12-27T12:00:00Z")}

	cases := []struct {
		raw   string
		valid bool
	}{
		{"2026-12-26", true},
		{"2026-12-27", true},
		{"2026-12-28", true},
		{"2026-12-25", false},
		{"2026-12-29", false},
		{"", false},
		{"2026-02-30", false},
		{"27-12-2026", false},
	}

	for _, tc := range cases {
		_, err := svc.ParseToday(tc.raw)
		if (err == nil) != tc.valid {
			t.Errorf("ParseToday(%q) err = %v; want valid=%v", tc.raw, err, tc.valid)
		}
	}
}

func TestGetStreakValidatesBeforeLookups(t *testing.T) {
	habits := &fakeHabits{err: lifestyle.ErrNotFound}
	svc := &Service{habits: habits, now: fixedClock("2026-12-27T12:00:00Z")}

	_, err := svc.GetStreak(context.Background(), someUserID, someHabitID, "")
	assertErrKind(t, err, &ValidationError{})
	if habits.getCalls != 0 {
		t.Fatalf("GetHabit called %d times; a missing today should be rejected first", habits.getCalls)
	}

	_, err = svc.GetStreak(context.Background(), someUserID, someHabitID, "2026-12-27")
	assertErrKind(t, err, ErrNotFound)
}

func TestStreakOnHasNoTodayWindow(t *testing.T) {
	habits := &fakeHabits{err: lifestyle.ErrNotFound}
	svc := &Service{habits: habits, now: fixedClock("2026-12-27T12:00:00Z")}

	_, err := svc.StreakOn(context.Background(), someUserID, someHabitID, testToday.AddDate(-3, 0, 0))
	assertErrKind(t, err, ErrNotFound)
	if habits.getCalls != 1 {
		t.Fatalf("GetHabit called %d times; a date years from now must still be looked up, not rejected", habits.getCalls)
	}
}

func TestFeedRecordsTodaysValue(t *testing.T) {
	counter := newStreakCounter(testToday)
	counter.feed(entriesFor(logged{0, "7.50"}, logged{1, "3.00"}), rule{})

	s := counter.streak(someHabitID, nil)
	if s.TodayValue == nil || *s.TodayValue != "7.50" {
		t.Fatalf("TodayValue = %v; want 7.50 from today's entry", s.TodayValue)
	}
	if s.Current != 2 || !s.DoneToday {
		t.Fatalf("streak = %+v; want 2 days, done today", s)
	}
}

func TestFeedLeavesTodaysValueEmptyWhenNotLogged(t *testing.T) {
	counter := newStreakCounter(testToday)
	counter.feed(entriesFor(logged{1, "3.00"}), rule{})

	if s := counter.streak(someHabitID, nil); s.TodayValue != nil || s.Current != 1 || s.DoneToday {
		t.Fatalf("streak = %+v; want no value today, 1 day, not done", s)
	}
}

func TestFeedReportsWhetherTheStreakCouldContinue(t *testing.T) {
	unbroken := newStreakCounter(testToday)
	if !unbroken.feed(entriesFor(logged{0, "1"}, logged{1, "1"}, logged{2, "1"}), rule{}) {
		t.Fatal("feed = false for three consecutive days; want true, so the caller fetches older entries")
	}

	broken := newStreakCounter(testToday)
	if broken.feed(entriesFor(logged{0, "1"}, logged{2, "1"}, logged{3, "1"}), rule{}) {
		t.Fatal("feed = true across a missed day; want false, so the caller stops")
	}
	if broken.current != 1 {
		t.Fatalf("current = %d; want 1 (the gap ends the streak)", broken.current)
	}
}
