package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"dailysync/internal/lifestyle"
)

func month(t *testing.T, s string) time.Time {
	t.Helper()

	m, err := time.Parse(monthLayout, s)
	if err != nil {
		t.Fatalf("bad test month %q: %v", s, err)
	}

	return m
}

func TestMonthStart(t *testing.T) {
	cases := map[string]string{
		"2026-12-01": "2026-12",
		"2026-12-31": "2026-12",
		"2027-01-01": "2027-01",
		"2028-02-29": "2028-02",
	}

	for day, want := range cases {
		got := monthStart(date(t, day))
		if got.Format(monthLayout) != want || got.Day() != 1 {
			t.Errorf("monthStart(%s) = %s; want the 1st of %s", day, got.Format(dateLayout), want)
		}
	}
}

func TestDaysInMonth(t *testing.T) {
	cases := map[string]int{"2026-12": 31, "2026-11": 30, "2027-02": 28, "2028-02": 29}

	for m, want := range cases {
		if got := (Month{Start: month(t, m)}).DaysInMonth(); got != want {
			t.Errorf("DaysInMonth(%s) = %d; want %d", m, got, want)
		}
	}
}

func TestParseMonthRange(t *testing.T) {
	first, last, err := parseMonthRange("2026-11", "2027-02")
	if err != nil {
		t.Fatalf("parseMonthRange: %v", err)
	}
	if first.Format(dateLayout) != "2026-11-01" || last.Format(dateLayout) != "2027-02-01" {
		t.Fatalf("range = %s..%s; want the first day of each month", first.Format(dateLayout), last.Format(dateLayout))
	}
}

func TestParseMonthRangeAllowsTwoYears(t *testing.T) {
	if _, _, err := parseMonthRange("2025-01", "2026-12"); err != nil {
		t.Fatalf("parseMonthRange for 24 months: %v; two calendar years must fit", err)
	}
}

func TestParseMonthRangeRejects(t *testing.T) {
	cases := map[string][2]string{
		"missing from":    {"", "2026-12"},
		"missing to":      {"2026-12", ""},
		"a date":          {"2026-12-01", "2026-12"},
		"bad month":       {"2026-13", "2026-12"},
		"backwards":       {"2026-12", "2026-11"},
		"too many months": {"2025-01", "2027-01"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := parseMonthRange(tc[0], tc[1])
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("err = %v; want *ValidationError", err)
			}
		})
	}
}

func TestFillMonthsAddsEmptyMonthsAcrossAYear(t *testing.T) {
	average := "6.00"
	stored := []Month{{Start: month(t, "2026-12"), DaysLogged: 2, DaysMet: 1, Total: "12.00", Average: &average}}

	months := fillMonths(month(t, "2026-11"), month(t, "2027-01"), stored)

	if len(months) != 3 {
		t.Fatalf("got %d months; want 3 (every month in the range)", len(months))
	}
	for i, want := range []string{"2026-11", "2026-12", "2027-01"} {
		if got := months[i].Start.Format(monthLayout); got != want {
			t.Errorf("month %d is %s; want %s", i, got, want)
		}
	}
	if months[1].DaysLogged != 2 || months[1].DaysMet != 1 || months[1].Total != "12.00" {
		t.Errorf("stored month = %+v; want it unchanged", months[1])
	}
	for _, i := range []int{0, 2} {
		if months[i].DaysLogged != 0 || months[i].DaysMet != 0 || months[i].Total != "0" || months[i].Average != nil {
			t.Errorf("empty month %d = %+v; want 0 days, total 0, no average", i, months[i])
		}
	}
}

func TestGetMonthlyValidatesBeforeLookingUpTheHabit(t *testing.T) {
	habits := &fakeHabits{}
	svc := &Service{habits: habits}

	_, err := svc.GetMonthly(context.Background(), someUserID, someHabitID, "2026-12", "")
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError", err)
	}
	if habits.calls != 0 {
		t.Fatal("looked up the habit for an invalid range")
	}
}

func TestGetMonthlyHidesOtherUsersHabits(t *testing.T) {
	svc := &Service{habits: &fakeHabits{err: lifestyle.ErrNotFound}}

	_, err := svc.GetMonthly(context.Background(), someUserID, someHabitID, "2026-11", "2026-12")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v; want ErrNotFound for a habit the user doesn't own", err)
	}
}
