package lifestyle

import (
	"context"
	"strings"
	"time"
)

type MetricKind string

const (
	MetricBoolean  MetricKind = "boolean"
	MetricCount    MetricKind = "count"
	MetricDuration MetricKind = "duration"
	MetricQuantity MetricKind = "quantity"
	MetricRating   MetricKind = "rating"
)

const (
	maxHabitNameRunes = 100
	maxUnitRunes      = 20
)

func (k MetricKind) valid() bool {
	switch k {
	case MetricBoolean, MetricCount, MetricDuration, MetricQuantity, MetricRating:
		return true
	}

	return false
}

func (k MetricKind) allowsUnit() bool {
	return k == MetricCount || k == MetricQuantity
}

func (k MetricKind) requiresUnit() bool {
	return k == MetricQuantity
}

type Habit struct {
	ID         string
	CategoryID string
	Name       string
	MetricKind MetricKind
	Unit       *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type NewHabit struct {
	CategoryID string
	Name       string
	MetricKind MetricKind
	Unit       *string
}

type HabitChanges struct {
	CategoryID *string
	Name       *string
	UnitSet    bool
	Unit       *string
	MetricKind *string
}

func (s *Service) CreateHabit(ctx context.Context, userID string, in NewHabit) (Habit, error) {
	name, err := normalizeName(in.Name, "habit name", maxHabitNameRunes)
	if err != nil {
		return Habit{}, err
	}
	if !in.MetricKind.valid() {
		return Habit{}, &ValidationError{Message: "metric_kind must be one of boolean, count, duration, quantity, rating"}
	}

	unit, err := normalizeUnit(in.Unit)
	if err != nil {
		return Habit{}, err
	}
	if err := checkUnit(in.MetricKind, unit); err != nil {
		return Habit{}, err
	}

	if !isUUID(in.CategoryID) {
		return Habit{}, ErrCategoryNotFound
	}

	return s.store.createHabit(ctx, userID, Habit{
		CategoryID: in.CategoryID,
		Name:       name,
		MetricKind: in.MetricKind,
		Unit:       unit,
	})
}

func (s *Service) ListHabits(ctx context.Context, userID, categoryID string) ([]Habit, error) {
	if categoryID != "" && !isUUID(categoryID) {
		return nil, &ValidationError{Message: "category_id must be a valid id"}
	}

	return s.store.listHabits(ctx, userID, categoryID)
}

func (s *Service) GetHabit(ctx context.Context, userID, habitID string) (Habit, error) {
	if !isUUID(habitID) {
		return Habit{}, ErrNotFound
	}

	return s.store.getHabit(ctx, userID, habitID)
}

func (s *Service) UpdateHabit(ctx context.Context, userID, habitID string, ch HabitChanges) (Habit, error) {
	if !isUUID(habitID) {
		return Habit{}, ErrNotFound
	}
	if ch.MetricKind != nil {
		return Habit{}, &ValidationError{Message: "metric_kind cannot be changed after a habit is created; create a new habit instead"}
	}

	var name string
	if ch.Name != nil {
		normalized, err := normalizeName(*ch.Name, "habit name", maxHabitNameRunes)
		if err != nil {
			return Habit{}, err
		}
		name = normalized
	}
	if ch.CategoryID != nil && !isUUID(*ch.CategoryID) {
		return Habit{}, ErrCategoryNotFound
	}

	var unit *string
	if ch.UnitSet {
		normalized, err := normalizeUnit(ch.Unit)
		if err != nil {
			return Habit{}, err
		}
		unit = normalized
	}

	h, err := s.store.getHabit(ctx, userID, habitID)
	if err != nil {
		return Habit{}, err
	}

	if ch.Name != nil {
		h.Name = name
	}
	if ch.CategoryID != nil {
		h.CategoryID = *ch.CategoryID
	}
	if ch.UnitSet {
		h.Unit = unit
	}
	if err := checkUnit(h.MetricKind, h.Unit); err != nil {
		return Habit{}, err
	}

	return s.store.updateHabit(ctx, userID, h)
}

func (s *Service) DeleteHabit(ctx context.Context, userID, habitID string) error {
	if !isUUID(habitID) {
		return ErrNotFound
	}

	return s.store.deleteHabit(ctx, userID, habitID)
}

func normalizeUnit(raw *string) (*string, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}

	unit, err := normalizeName(*raw, "unit", maxUnitRunes)
	if err != nil {
		return nil, err
	}

	return &unit, nil
}

func checkUnit(kind MetricKind, unit *string) error {
	if unit != nil && !kind.allowsUnit() {
		return &ValidationError{Message: "unit is only allowed for count and quantity habits"}
	}
	if unit == nil && kind.requiresUnit() {
		return &ValidationError{Message: `quantity habits need a unit, e.g. "L" or "km"`}
	}

	return nil
}
