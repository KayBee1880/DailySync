package analytics

import (
	"context"
	"fmt"
	"time"
)

const (
	monthLayout = "2006-01"
	maxMonths   = 24
)

type Month struct {
	Start      time.Time
	DaysLogged int
	DaysMet    int
	Total      string
	Average    *string
}

func (m Month) DaysInMonth() int {
	return m.Start.AddDate(0, 1, -1).Day()
}

type MonthlySummary struct {
	HabitID string
	From    time.Time
	To      time.Time
	Months  []Month
}

func (s *Service) GetMonthly(ctx context.Context, userID, habitID, from, to string) (MonthlySummary, error) {
	first, last, err := parseMonthRange(from, to)
	if err != nil {
		return MonthlySummary{}, err
	}

	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return MonthlySummary{}, err
	}

	stored, err := s.store.listMonths(ctx, userID, habit.ID, first, last)
	if err != nil {
		return MonthlySummary{}, err
	}

	return MonthlySummary{
		HabitID: habit.ID,
		From:    first,
		To:      last,
		Months:  fillMonths(first, last, stored),
	}, nil
}

func parseMonthRange(from, to string) (time.Time, time.Time, error) {
	if from == "" || to == "" {
		return time.Time{}, time.Time{}, &ValidationError{Message: "from and to query parameters are required (YYYY-MM)"}
	}

	first, err := time.Parse(monthLayout, from)
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{Message: "from must be a month in YYYY-MM format"}
	}
	last, err := time.Parse(monthLayout, to)
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{Message: "to must be a month in YYYY-MM format"}
	}
	if last.Before(first) {
		return time.Time{}, time.Time{}, &ValidationError{Message: "to must not be before from"}
	}

	months := (last.Year()-first.Year())*12 + int(last.Month()-first.Month()) + 1
	if months > maxMonths {
		return time.Time{}, time.Time{}, &ValidationError{Message: fmt.Sprintf("the range can cover at most %d months", maxMonths)}
	}

	return first, last, nil
}

func monthStart(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func fillMonths(first, last time.Time, stored []Month) []Month {
	byStart := make(map[string]Month, len(stored))
	for _, m := range stored {
		byStart[m.Start.Format(monthLayout)] = m
	}

	var months []Month
	for start := first; !start.After(last); start = start.AddDate(0, 1, 0) {
		if m, ok := byStart[start.Format(monthLayout)]; ok {
			months = append(months, m)
			continue
		}
		months = append(months, Month{Start: start, Total: "0"})
	}

	return months
}
