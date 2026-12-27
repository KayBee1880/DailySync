package goals

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"dailysync/internal/lifestyle"
)

type Comparison string

const (
	AtLeast Comparison = "at_least"
	AtMost  Comparison = "at_most"
)

func (c Comparison) valid() bool {
	return c == AtLeast || c == AtMost
}

type Goal struct {
	HabitID    string
	Comparison Comparison
	Target     string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (s *Service) PutGoal(ctx context.Context, userID, habitID string, comparison Comparison, target string) (Goal, bool, error) {
	if !comparison.valid() {
		return Goal{}, false, &ValidationError{Message: "comparison must be at_least or at_most"}
	}
	if target == "" {
		return Goal{}, false, &ValidationError{Message: "target is required"}
	}

	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return Goal{}, false, err
	}

	canonical, err := lifestyle.ParseValue(habit.MetricKind, target)
	if err != nil {
		var verr *lifestyle.ValidationError
		if errors.As(err, &verr) {
			return Goal{}, false, &ValidationError{Message: "target: " + verr.Message}
		}
		return Goal{}, false, err
	}

	return s.store.upsertGoal(ctx, userID, habit.ID, comparison, canonical)
}

func (s *Service) GetGoal(ctx context.Context, userID, habitID string) (Goal, error) {
	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return Goal{}, err
	}

	return s.store.getGoal(ctx, userID, habit.ID)
}

func (s *Service) DeleteGoal(ctx context.Context, userID, habitID string) error {
	habit, err := s.ownedHabit(ctx, userID, habitID)
	if err != nil {
		return err
	}

	return s.store.deleteGoal(ctx, userID, habit.ID)
}

type rule struct {
	comparison Comparison
	target     *big.Rat
}

func ruleFor(g *Goal) (rule, error) {
	if g == nil {
		return rule{}, nil
	}

	target, ok := new(big.Rat).SetString(g.Target)
	if !ok {
		return rule{}, fmt.Errorf("goals: stored target %q is not a number", g.Target)
	}

	return rule{comparison: g.Comparison, target: target}, nil
}

func (r rule) met(value string) bool {
	v, ok := new(big.Rat).SetString(value)
	if !ok {
		return false
	}

	switch r.comparison {
	case AtLeast:
		return v.Cmp(r.target) >= 0
	case AtMost:
		return v.Cmp(r.target) <= 0
	default:
		return v.Sign() > 0
	}
}
