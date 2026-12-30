package goals

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/lifestyle"
)

var ErrNotFound = errors.New("goals: not found")

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type HabitSource interface {
	GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error)
	RecentEntries(ctx context.Context, userID, habitID string, upTo time.Time, limit int) ([]lifestyle.Entry, error)
	RecentEntriesForHabits(ctx context.Context, userID string, habitIDs []string, upTo time.Time, limit int) (map[string][]lifestyle.Entry, error)
}

type Service struct {
	store  *store
	habits HabitSource
	now    func() time.Time
}

func NewService(pool *pgxpool.Pool, habits HabitSource) *Service {
	return &Service{store: &store{pool: pool}, habits: habits, now: time.Now}
}

func (s *Service) ownedHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error) {
	habit, err := s.habits.GetHabit(ctx, userID, habitID)
	if err != nil {
		return lifestyle.Habit{}, fromLifestyle(err)
	}

	return habit, nil
}

func fromLifestyle(err error) error {
	var verr *lifestyle.ValidationError
	switch {
	case errors.Is(err, lifestyle.ErrNotFound):
		return ErrNotFound
	case errors.As(err, &verr):
		return &ValidationError{Message: verr.Message}
	}

	return err
}
