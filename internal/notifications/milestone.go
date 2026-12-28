package notifications

import (
	"time"

	"dailysync/internal/goals"
)

var milestones = []int{3, 7, 30, 100}

func highestMilestone(streak int) int {
	best := 0
	for _, m := range milestones {
		if m <= streak {
			best = m
		}
	}

	return best
}

func anchorDay(occurredAt, entryDate time.Time) time.Time {
	y, m, d := occurredAt.UTC().Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	if entryDate.Equal(day.AddDate(0, 0, 1)) {
		return entryDate
	}

	return day
}

func runStart(s goals.Streak) (time.Time, bool) {
	if s.Current == 0 {
		return time.Time{}, false
	}

	end := s.Today
	if !s.DoneToday {
		end = end.AddDate(0, 0, -1)
	}

	return end.AddDate(0, 0, -(s.Current - 1)), true
}
