package analytics

import (
	"context"
	"errors"
	"testing"

	"dailysync/internal/lifestyle"
)

func TestWeekStartIsMonday(t *testing.T) {
	cases := map[string]string{
		"2026-12-21": "2026-12-21",
		"2026-12-23": "2026-12-21",
		"2026-12-27": "2026-12-21",
		"2026-12-28": "2026-12-28",
		"2027-01-01": "2026-12-28",
		"2028-03-01": "2028-02-28",
	}

	for day, want := range cases {
		if got := weekStart(date(t, day)).Format(dateLayout); got != want {
			t.Errorf("weekStart(%s) = %s; want %s", day, got, want)
		}
	}
}

func TestParseWeekRange(t *testing.T) {
	first, last, err := parseWeekRange("2026-12-23", "2027-01-01")
	if err != nil {
		t.Fatalf("parseWeekRange: %v", err)
	}
	if first.Format(dateLayout) != "2026-12-21" || last.Format(dateLayout) != "2026-12-28" {
		t.Fatalf("range = %s..%s; want both ends moved to their Monday", first.Format(dateLayout), last.Format(dateLayout))
	}
}

func TestParseWeekRangeAllowsAYear(t *testing.T) {
	if _, _, err := parseWeekRange("2026-01-01", "2026-12-31"); err != nil {
		t.Fatalf("parseWeekRange for one calendar year: %v; a full year must fit", err)
	}
}

func TestParseWeekRangeRejects(t *testing.T) {
	cases := map[string][2]string{
		"missing from":   {"", "2026-12-27"},
		"missing to":     {"2026-12-27", ""},
		"bad from":       {"27-12-2026", "2026-12-27"},
		"bad to":         {"2026-12-27", "2026-02-30"},
		"backwards":      {"2026-12-27", "2026-12-20"},
		"too many weeks": {"2025-01-01", "2026-12-27"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := parseWeekRange(tc[0], tc[1])
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("err = %v; want *ValidationError", err)
			}
		})
	}
}

func TestFillWeeksAddsEmptyWeeks(t *testing.T) {
	average := "20.00"
	stored := []Week{{Start: date(t, "2026-12-14"), DaysLogged: 2, Total: "40.00", Average: &average}}

	weeks := fillWeeks(date(t, "2026-12-07"), date(t, "2026-12-21"), stored)

	if len(weeks) != 3 {
		t.Fatalf("got %d weeks; want 3 (every week in the range)", len(weeks))
	}
	for i, want := range []string{"2026-12-07", "2026-12-14", "2026-12-21"} {
		if got := weeks[i].Start.Format(dateLayout); got != want {
			t.Errorf("week %d starts %s; want %s", i, got, want)
		}
	}
	if weeks[1].DaysLogged != 2 || weeks[1].Total != "40.00" {
		t.Errorf("stored week = %+v; want it unchanged", weeks[1])
	}
	for _, i := range []int{0, 2} {
		if weeks[i].DaysLogged != 0 || weeks[i].Total != "0" || weeks[i].Average != nil {
			t.Errorf("empty week %d = %+v; want 0 days, total 0, no average", i, weeks[i])
		}
	}
}

func TestGetWeeklyValidatesBeforeLookingUpTheHabit(t *testing.T) {
	habits := &fakeHabits{}
	svc := &Service{habits: habits}

	_, err := svc.GetWeekly(context.Background(), someUserID, someHabitID, "", "")
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError", err)
	}
	if habits.calls != 0 {
		t.Fatal("looked up the habit for an invalid range")
	}
}

func TestGetWeeklyHidesOtherUsersHabits(t *testing.T) {
	svc := &Service{habits: &fakeHabits{err: lifestyle.ErrNotFound}}

	_, err := svc.GetWeekly(context.Background(), someUserID, someHabitID, "2026-12-21", "2026-12-27")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v; want ErrNotFound", err)
	}
}
