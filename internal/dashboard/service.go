package dashboard

import (
	"context"
	"errors"
	"time"

	"dailysync/internal/analytics"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type HabitSource interface {
	ListHabits(ctx context.Context, userID, categoryID string) ([]lifestyle.Habit, error)
	ListCategories(ctx context.Context, userID string) ([]lifestyle.Category, error)
}

type StreakSource interface {
	ParseToday(raw string) (time.Time, error)
	StreaksOn(ctx context.Context, userID string, habits []lifestyle.Habit, day time.Time) (map[string]goals.Streak, error)
}

type PeriodSource interface {
	CurrentPeriods(ctx context.Context, userID string, habitIDs []string, day time.Time) (map[string]analytics.Periods, error)
}

type NotificationSource interface {
	UnreadCount(ctx context.Context, userID string) (int, error)
}

type Service struct {
	habits        HabitSource
	streaks       StreakSource
	periods       PeriodSource
	notifications NotificationSource
}

func NewService(habits HabitSource, streaks StreakSource, periods PeriodSource, notifications NotificationSource) *Service {
	return &Service{habits: habits, streaks: streaks, periods: periods, notifications: notifications}
}

type Dashboard struct {
	Today               time.Time
	UnreadNotifications int
	Habits              []HabitSummary
}

type HabitSummary struct {
	Habit    lifestyle.Habit
	Category lifestyle.Category
	Streak   goals.Streak
	Periods  analytics.Periods
}

func (s *Service) Get(ctx context.Context, userID, today string) (Dashboard, error) {
	day, err := s.streaks.ParseToday(today)
	if err != nil {
		var verr *goals.ValidationError
		if errors.As(err, &verr) {
			return Dashboard{}, &ValidationError{Message: verr.Message}
		}
		return Dashboard{}, err
	}

	habits, err := s.habits.ListHabits(ctx, userID, "")
	if err != nil {
		return Dashboard{}, err
	}

	categories, err := s.habits.ListCategories(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}

	streaks, err := s.streaks.StreaksOn(ctx, userID, habits, day)
	if err != nil {
		return Dashboard{}, err
	}

	ids := make([]string, len(habits))
	for i, h := range habits {
		ids[i] = h.ID
	}

	periods, err := s.periods.CurrentPeriods(ctx, userID, ids, day)
	if err != nil {
		return Dashboard{}, err
	}

	unread, err := s.notifications.UnreadCount(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}

	return Dashboard{
		Today:               day,
		UnreadNotifications: unread,
		Habits:              summarize(habits, categories, streaks, periods),
	}, nil
}

func summarize(habits []lifestyle.Habit, categories []lifestyle.Category, streaks map[string]goals.Streak, periods map[string]analytics.Periods) []HabitSummary {
	byID := make(map[string]lifestyle.Category, len(categories))
	for _, c := range categories {
		byID[c.ID] = c
	}

	summaries := make([]HabitSummary, 0, len(habits))
	for _, h := range habits {
		category, ok := byID[h.CategoryID]
		if !ok {
			category = lifestyle.Category{ID: h.CategoryID}
		}

		summaries = append(summaries, HabitSummary{
			Habit:    h,
			Category: category,
			Streak:   streaks[h.ID],
			Periods:  periods[h.ID],
		})
	}

	return summaries
}
