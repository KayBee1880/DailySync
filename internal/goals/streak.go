package goals

import (
	"context"
	"errors"
	"time"
)

const (
	dateLayout     = "2006-01-02"
	streakPageSize = 400
)

type Streak struct {
	HabitID   string
	Today     time.Time
	Current   int
	DoneToday bool
	Goal      *Goal
}

func (s *Service) GetStreak(ctx context.Context, userID, habitID, today string) (Streak, error) {
	day, err := s.parseToday(today)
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

	return Streak{
		HabitID:   habit.ID,
		Today:     day,
		Current:   counter.current,
		DoneToday: counter.doneToday,
		Goal:      goal,
	}, nil
}

func (s *Service) countStreak(ctx context.Context, userID, habitID string, today time.Time, goal *Goal) (*streakCounter, error) {
	r, err := ruleFor(goal)
	if err != nil {
		return nil, err
	}

	counter := newStreakCounter(today)
	upTo := today
	for {
		entries, err := s.habits.RecentEntries(ctx, userID, habitID, upTo, streakPageSize)
		if err != nil {
			return nil, fromLifestyle(err)
		}

		for _, e := range entries {
			if !counter.add(e.Date, r.met(e.Value)) {
				return counter, nil
			}
		}
		if len(entries) < streakPageSize {
			return counter, nil
		}

		upTo = entries[len(entries)-1].Date.AddDate(0, 0, -1)
	}
}

func (s *Service) parseToday(raw string) (time.Time, error) {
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
	today     time.Time
	next      time.Time
	current   int
	doneToday bool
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
