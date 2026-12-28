package analytics

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/lifestyle"
)

var ErrNotFound = errors.New("analytics: not found")

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type HabitSource interface {
	GetHabit(ctx context.Context, userID, habitID string) (lifestyle.Habit, error)
}

type Service struct {
	store  *store
	habits HabitSource
}

func NewService(pool *pgxpool.Pool, habits HabitSource) *Service {
	return &Service{store: &store{pool: pool}, habits: habits}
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
