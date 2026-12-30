package goals

import (
	"context"
	"errors"
	"time"

	"dailysync/internal/lifestyle"
)

const (
	dateLayout     = "2006-01-02"
	streakPageSize = 400
	batchWindow    = 60
)

type Streak struct {
	HabitID    string
	Today      time.Time
	Current    int
	DoneToday  bool
	TodayValue *string
	Goal       *Goal
}

func (s *Service) GetStreak(ctx context.Context, userID, habitID, today string) (Streak, error) {
	day, err := s.ParseToday(today)
	if err != nil {
		return Streak{}, err
	}

	return s.StreakOn(ctx, userID, habitID, day)
}

func (s *Service) StreakOn(ctx context.Context, userID, habitID string, day time.Time) (Streak, error) {
	y, m, d := day.Date()
	day = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return Streak{}, err
	}

	var goal *Goal
	g, err := s.store.getGoal(ctx, userID, habit.ID)
	switch {
	case err == nil:
		goal = &g
	case !errors.Is(err, ErrNotFound):
		return Streak{}, err
	}

	counter, err := s.countStreak(ctx, userID, habit.ID, day, goal)
	if err != nil {
		return Streak{}, err
	}

	return counter.streak(habit.ID, goal), nil
}

func (s *Service) StreaksOn(ctx context.Context, userID string, habits []lifestyle.Habit, day time.Time) (map[string]Streak, error) {
	y, m, d := day.Date()
	day = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	streaks := make(map[string]Streak, len(habits))
	if len(habits) == 0 {
		return streaks, nil
	}

	ids := make([]string, len(habits))
	for i, h := range habits {
		ids[i] = h.ID
	}

	goals, err := s.store.listGoals(ctx, userID, ids)
	if err != nil {
		return nil, err
	}

	recent, err := s.habits.RecentEntriesForHabits(ctx, userID, ids, day, batchWindow)
	if err != nil {
		return nil, fromLifestyle(err)
	}

	for _, id := range ids {
		var goal *Goal
		if g, ok := goals[id]; ok {
			goal = &g
		}

		r, err := ruleFor(goal)
		if err != nil {
			return nil, err
		}

		counter := newStreakCounter(day)
		entries := recent[id]
		if counter.feed(entries, r) && len(entries) == batchWindow {
			upTo := entries[len(entries)-1].Date.AddDate(0, 0, -1)
			if err := s.continueStreak(ctx, userID, id, counter, r, upTo); err != nil {
				return nil, err
			}
		}

		streaks[id] = counter.streak(id, goal)
	}

	return streaks, nil
}

func (s *Service) countStreak(ctx context.Context, userID, habitID string, today time.Time, goal *Goal) (*streakCounter, error) {
	r, err := ruleFor(goal)
	if err != nil {
		return nil, err
	}

	counter := newStreakCounter(today)
	if err := s.continueStreak(ctx, userID, habitID, counter, r, today); err != nil {
		return nil, err
	}

	return counter, nil
}

func (s *Service) continueStreak(ctx context.Context, userID, habitID string, counter *streakCounter, r rule, upTo time.Time) error {
	for {
		entries, err := s.habits.RecentEntries(ctx, userID, habitID, upTo, streakPageSize)
		if err != nil {
			return fromLifestyle(err)
		}

		if !counter.feed(entries, r) || len(entries) < streakPageSize {
			return nil
		}

		upTo = entries[len(entries)-1].Date.AddDate(0, 0, -1)
	}
}

func (s *Service) ParseToday(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, &ValidationError{Message: "today query parameter is required (YYYY-MM-DD, the user's local date)"}
	}

	day, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, &ValidationError{Message: "today must be a calendar date in YYYY-MM-DD format"}
	}

	y, m, d := s.now().UTC().Date()
	utcToday := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if day.Before(utcToday.AddDate(0, 0, -1)) || day.After(utcToday.AddDate(0, 0, 1)) {
		return time.Time{}, &ValidationError{Message: "today must be within one day of the current UTC date"}
	}

	return day, nil
}

type streakCounter struct {
	today      time.Time
	next       time.Time
	current    int
	doneToday  bool
	todayValue *string
}

func (c *streakCounter) feed(entries []lifestyle.Entry, r rule) bool {
	for _, e := range entries {
		if e.Date.Equal(c.today) {
			value := e.Value
			c.todayValue = &value
		}
		if !c.add(e.Date, r.met(e.Value)) {
			return false
		}
	}

	return true
}

func (c *streakCounter) streak(habitID string, goal *Goal) Streak {
	return Streak{
		HabitID:    habitID,
		Today:      c.today,
		Current:    c.current,
		DoneToday:  c.doneToday,
		TodayValue: c.todayValue,
		Goal:       goal,
	}
}

func newStreakCounter(today time.Time) *streakCounter {
	return &streakCounter{today: today, next: today}
}

func (c *streakCounter) add(day time.Time, met bool) bool {
	if c.next.Equal(c.today) && !day.Equal(c.today) {
		c.next = c.today.AddDate(0, 0, -1)
	}
	if !day.Equal(c.next) {
		return false
	}

	if met {
		c.current++
		if day.Equal(c.today) {
			c.doneToday = true
		}
	} else if !day.Equal(c.today) {
		return false
	}

	c.next = day.AddDate(0, 0, -1)
	return true
}
