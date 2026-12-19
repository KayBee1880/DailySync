package lifestyle

import (
	"context"
	"errors"
	"testing"
)

const someHabitID = "0b7e3c52-6a1f-4d8e-9c2b-5f4a3e2d1c0b"

func strPtr(s string) *string {
	return &s
}

func TestMetricKindRules(t *testing.T) {
	cases := []struct {
		kind         MetricKind
		valid        bool
		allowsUnit   bool
		requiresUnit bool
	}{
		{MetricBoolean, true, false, false},
		{MetricCount, true, true, false},
		{MetricDuration, true, false, false},
		{MetricQuantity, true, true, true},
		{MetricRating, true, false, false},
		{"minutes", false, false, false},
		{"", false, false, false},
	}

	for _, tc := range cases {
		if got := tc.kind.valid(); got != tc.valid {
			t.Errorf("%q.valid() = %v; want %v", tc.kind, got, tc.valid)
		}
		if got := tc.kind.allowsUnit(); got != tc.allowsUnit {
			t.Errorf("%q.allowsUnit() = %v; want %v", tc.kind, got, tc.allowsUnit)
		}
		if got := tc.kind.requiresUnit(); got != tc.requiresUnit {
			t.Errorf("%q.requiresUnit() = %v; want %v", tc.kind, got, tc.requiresUnit)
		}
	}
}

func TestNormalizeUnit(t *testing.T) {
	cases := []struct {
		name string
		in   *string
		want *string
	}{
		{"absent", nil, nil},
		{"empty means no unit", strPtr(""), nil},
		{"whitespace means no unit", strPtr("   "), nil},
		{"trimmed", strPtr("  km "), strPtr("km")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeUnit(tc.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("normalizeUnit = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestCreateHabitValidatesBeforeStore(t *testing.T) {
	svc := &Service{}
	validCategory := "73b4cc63-f1d8-4f28-9be8-17b55a00eb97"

	cases := []struct {
		name    string
		in      NewHabit
		wantErr error
	}{
		{"empty name", NewHabit{CategoryID: validCategory, Name: " ", MetricKind: MetricCount}, &ValidationError{}},
		{"unknown kind", NewHabit{CategoryID: validCategory, Name: "Run", MetricKind: "minutes"}, &ValidationError{}},
		{"unit on boolean", NewHabit{CategoryID: validCategory, Name: "Meditate", MetricKind: MetricBoolean, Unit: strPtr("times")}, &ValidationError{}},
		{"unit on rating", NewHabit{CategoryID: validCategory, Name: "Mood", MetricKind: MetricRating, Unit: strPtr("stars")}, &ValidationError{}},
		{"quantity without unit", NewHabit{CategoryID: validCategory, Name: "Water", MetricKind: MetricQuantity}, &ValidationError{}},
		{"malformed category", NewHabit{CategoryID: "nope", Name: "Water", MetricKind: MetricQuantity, Unit: strPtr("L")}, ErrCategoryNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateHabit(context.Background(), someUserID, tc.in)
			assertErrKind(t, err, tc.wantErr)
		})
	}
}

func TestUpdateHabitValidatesBeforeStore(t *testing.T) {
	svc := &Service{}

	cases := []struct {
		name    string
		habitID string
		ch      HabitChanges
		wantErr error
	}{
		{"malformed habit id", "nope", HabitChanges{Name: strPtr("Run")}, ErrNotFound},
		{"metric kind change", someHabitID, HabitChanges{MetricKind: strPtr("rating")}, &ValidationError{}},
		{"empty name", someHabitID, HabitChanges{Name: strPtr("  ")}, &ValidationError{}},
		{"malformed category", someHabitID, HabitChanges{CategoryID: strPtr("nope")}, ErrCategoryNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateHabit(context.Background(), someUserID, tc.habitID, tc.ch)
			assertErrKind(t, err, tc.wantErr)
		})
	}
}

func TestListHabitsRejectsMalformedCategoryFilter(t *testing.T) {
	svc := &Service{}

	_, err := svc.ListHabits(context.Background(), someUserID, "not-a-uuid")

	assertErrKind(t, err, &ValidationError{})
}

func TestGetAndDeleteHabitMalformedIDIsNotFound(t *testing.T) {
	svc := &Service{}

	if _, err := svc.GetHabit(context.Background(), someUserID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetHabit err = %v; want ErrNotFound", err)
	}
	if err := svc.DeleteHabit(context.Background(), someUserID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteHabit err = %v; want ErrNotFound", err)
	}
}

func assertErrKind(t *testing.T, err, want error) {
	t.Helper()

	if _, isValidation := want.(*ValidationError); isValidation {
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Fatalf("err = %v; want *ValidationError", err)
		}
		return
	}

	if !errors.Is(err, want) {
		t.Fatalf("err = %v; want %v", err, want)
	}
}
