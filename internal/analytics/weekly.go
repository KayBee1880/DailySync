package analytics

import (
	"context"
	"fmt"
	"time"
)

const (
	dateLayout = "2006-01-02"
	maxWeeks   = 53
)

type Week struct {
	Start      time.Time
	DaysLogged int
	Total      string
	Average    *string
}

type WeeklySummary struct {
	HabitID string
	From    time.Time
	To      time.Time
	Weeks   []Week
}

func (s *Service) GetWeekly(ctx context.Context, userID, habitID, from, to string) (WeeklySummary, error) {
	first, last, err := parseWeekRange(from, to)
	if err != nil {
		return WeeklySummary{}, err
	}

	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return WeeklySummary{}, err
	}

	stored, err := s.store.listWeeks(ctx, userID, habit.ID, first, last)
	if err != nil {
		return WeeklySummary{}, err
	}

	return WeeklySummary{
		HabitID: habit.ID,
		From:    first,
		To:      last.AddDate(0, 0, 6),
		Weeks:   fillWeeks(first, last, stored),
	}, nil
}

func parseWeekRange(from, to string) (time.Time, time.Time, error) {
	if from == "" || to == "" {
		return time.Time{}, time.Time{}, &ValidationError{Message: "from and to query parameters are required (YYYY-MM-DD)"}
	}

	f, err := time.Parse(dateLayout, from)
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{Message: "from must be a calendar date in YYYY-MM-DD format"}
	}
	t, err := time.Parse(dateLayout, to)
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{Message: "to must be a calendar date in YYYY-MM-DD format"}
	}
	if t.Before(f) {
		return time.Time{}, time.Time{}, &ValidationError{Message: "to must not be before from"}
	}

	first, last := weekStart(f), weekStart(t)
	if weeks := int(last.Sub(first).Hours()/24)/7 + 1; weeks > maxWeeks {
		return time.Time{}, time.Time{}, &ValidationError{Message: fmt.Sprintf("the range can cover at most %d weeks", maxWeeks)}
	}

	return first, last, nil
}

func weekStart(day time.Time) time.Time {
	sinceMonday := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -sinceMonday)
}

func fillWeeks(first, last time.Time, stored []Week) []Week {
	byStart := make(map[string]Week, len(stored))
	for _, w := range stored {
		byStart[w.Start.Format(dateLayout)] = w
	}

	var weeks []Week
	for start := first; !start.After(last); start = start.AddDate(0, 0, 7) {
		if w, ok := byStart[start.Format(dateLayout)]; ok {
			weeks = append(weeks, w)
			continue
		}
		weeks = append(weeks, Week{Start: start, Total: "0"})
	}

	return weeks
}
