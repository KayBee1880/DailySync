package analytics

import (
	"context"
	"time"
)

type Periods struct {
	Week  Week
	Month Month
}

func (s *Service) CurrentPeriods(ctx context.Context, userID string, habitIDs []string, day time.Time) (map[string]Periods, error) {
	week, month := weekStart(day), monthStart(day)

	periods := make(map[string]Periods, len(habitIDs))
	for _, id := range habitIDs {
		periods[id] = Periods{
			Week:  Week{Start: week, Total: "0"},
			Month: Month{Start: month, Total: "0"},
		}
	}
	if len(habitIDs) == 0 {
		return periods, nil
	}

	weeks, err := s.store.weeksStarting(ctx, userID, habitIDs, week)
	if err != nil {
		return nil, err
	}
	months, err := s.store.monthsStarting(ctx, userID, habitIDs, month)
	if err != nil {
		return nil, err
	}

	for id, w := range weeks {
		p := periods[id]
		p.Week = w
		periods[id] = p
	}
	for id, m := range months {
		p := periods[id]
		p.Month = m
		periods[id] = p
	}

	return periods, nil
}
