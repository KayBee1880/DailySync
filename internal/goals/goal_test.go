package goals

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"dailysync/internal/lifestyle"
)

func TestRuleMet(t *testing.T) {
	cases := []struct {
		name  string
		goal  *Goal
		value string
		want  bool
	}{
		{"no goal, zero", nil, "0.00", false},
		{"no goal, positive", nil, "1.00", true},
		{"at_least below", &Goal{Comparison: AtLeast, Target: "8.00"}, "7.00", false},
		{"at_least equal", &Goal{Comparison: AtLeast, Target: "8.00"}, "8.00", true},
		{"at_least just above", &Goal{Comparison: AtLeast, Target: "2.50"}, "2.51", true},
		{"at_least just below", &Goal{Comparison: AtLeast, Target: "2.50"}, "2.49", false},
		{"at_most zero kept", &Goal{Comparison: AtMost, Target: "0.00"}, "0.00", true},
		{"at_most zero broken", &Goal{Comparison: AtMost, Target: "0.00"}, "1.00", false},
		{"at_most equal", &Goal{Comparison: AtMost, Target: "120.50"}, "120.50", true},
		{"unparseable value", nil, "abc", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ruleFor(tc.goal)
			if err != nil {
				t.Fatalf("ruleFor: %v", err)
			}
			if got := r.met(tc.value); got != tc.want {
				t.Fatalf("met(%q) = %v; want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestRuleForRejectsCorruptTarget(t *testing.T) {
	if _, err := ruleFor(&Goal{Comparison: AtLeast, Target: "eight"}); err == nil {
		t.Fatal("ruleFor accepted a non-numeric target; want an error")
	}
}

func TestPutGoalValidatesBeforeStore(t *testing.T) {
	countHabit := lifestyle.Habit{ID: someHabitID, MetricKind: lifestyle.MetricCount}
	ratingHabit := lifestyle.Habit{ID: someHabitID, MetricKind: lifestyle.MetricRating}

	cases := []struct {
		name       string
		habits     *fakeHabits
		comparison Comparison
		target     string
		wantErr    error
	}{
		{"unknown comparison", &fakeHabits{habit: countHabit}, "more_than", "8", &ValidationError{}},
		{"missing comparison", &fakeHabits{habit: countHabit}, "", "8", &ValidationError{}},
		{"missing target", &fakeHabits{habit: countHabit}, AtLeast, "", &ValidationError{}},
		{"habit not found", &fakeHabits{err: lifestyle.ErrNotFound}, AtLeast, "8", ErrNotFound},
		{"fractional count", &fakeHabits{habit: countHabit}, AtLeast, "2.5", &ValidationError{}},
		{"rating out of range", &fakeHabits{habit: ratingHabit}, AtLeast, "11", &ValidationError{}},
		{"exponent target", &fakeHabits{habit: countHabit}, AtLeast, "1e3", &ValidationError{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{habits: tc.habits}
			_, _, err := svc.PutGoal(context.Background(), someUserID, someHabitID, tc.comparison, tc.target)
			assertErrKind(t, err, tc.wantErr)
		})
	}
}

func TestPutGoalChecksInputBeforeLookingUpHabit(t *testing.T) {
	habits := &fakeHabits{err: lifestyle.ErrNotFound}
	svc := &Service{habits: habits}

	_, _, err := svc.PutGoal(context.Background(), someUserID, someHabitID, "sideways", "8")
	assertErrKind(t, err, &ValidationError{})
	if habits.getCalls != 0 {
		t.Fatalf("GetHabit called %d times; a bad comparison should be rejected without any lookup", habits.getCalls)
	}
}

func TestTargetErrorsNameTheField(t *testing.T) {
	svc := &Service{habits: &fakeHabits{habit: lifestyle.Habit{ID: someHabitID, MetricKind: lifestyle.MetricCount}}}

	_, _, err := svc.PutGoal(context.Background(), someUserID, someHabitID, AtLeast, "2.5")

	var verr *ValidationError
	if !errors.As(err, &verr) || !strings.HasPrefix(verr.Message, "target: ") {
		t.Fatalf("err = %v; want a validation error starting with %q", err, "target: ")
	}
}

func TestGoalLookupsReturnNotFoundForOtherUsersHabits(t *testing.T) {
	svc := &Service{habits: &fakeHabits{err: lifestyle.ErrNotFound}}

	_, err := svc.GetGoal(context.Background(), someUserID, someHabitID)
	assertErrKind(t, err, ErrNotFound)

	assertErrKind(t, svc.DeleteGoal(context.Background(), someUserID, someHabitID), ErrNotFound)
}

func TestFromLifestyle(t *testing.T) {
	if err := fromLifestyle(fmt.Errorf("wrapped: %w", lifestyle.ErrNotFound)); !errors.Is(err, ErrNotFound) {
		t.Errorf("lifestyle not found became %v; want goals.ErrNotFound", err)
	}

	var verr *ValidationError
	if err := fromLifestyle(&lifestyle.ValidationError{Message: "bad"}); !errors.As(err, &verr) || verr.Message != "bad" {
		t.Errorf("lifestyle validation error became %v; want goals.ValidationError with the same message", err)
	}

	other := errors.New("connection refused")
	if err := fromLifestyle(other); err != other {
		t.Errorf("unexpected error became %v; want it passed through unchanged", err)
	}
}
