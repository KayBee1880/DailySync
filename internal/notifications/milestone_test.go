package notifications

import (
	"testing"
	"time"

	"dailysync/internal/goals"
)

func TestHighestMilestone(t *testing.T) {
	cases := map[int]int{0: 0, 2: 0, 3: 3, 6: 3, 7: 7, 8: 7, 29: 7, 30: 30, 31: 30, 99: 30, 100: 100, 365: 100}

	for streak, want := range cases {
		if got := highestMilestone(streak); got != want {
			t.Errorf("highestMilestone(%d) = %d; want %d", streak, got, want)
		}
	}
}

func TestAnchorDay(t *testing.T) {
	occurred := time.Date(2026, time.December, 28, 23, 30, 0, 0, time.FixedZone("UTC-5", -5*60*60))

	cases := []struct {
		name  string
		entry string
		want  string
	}{
		{"entry for the event's UTC day", "2026-12-29", "2026-12-29"},
		{"backfilled entry", "2026-12-20", "2026-12-29"},
		{"entry a day ahead of UTC", "2026-12-30", "2026-12-30"},
		{"entry two days ahead is not trusted", "2026-12-31", "2026-12-29"},
	}

	for _, tc := range cases {
		if got := anchorDay(occurred, date(t, tc.entry)).Format(dateLayout); got != tc.want {
			t.Errorf("%s: anchorDay = %s; want %s (occurred_at is %s in UTC)", tc.name, got, tc.want, occurred.UTC().Format(time.RFC3339))
		}
	}
}

func TestRunStart(t *testing.T) {
	today := date(t, "2026-12-28")

	cases := []struct {
		name   string
		streak goals.Streak
		want   string
		ok     bool
	}{
		{"done today", goals.Streak{Today: today, Current: 3, DoneToday: true}, "2026-12-26", true},
		{"today still open", goals.Streak{Today: today, Current: 3}, "2026-12-25", true},
		{"no streak", goals.Streak{Today: today}, "", false},
	}

	for _, tc := range cases {
		start, ok := runStart(tc.streak)
		if ok != tc.ok || (ok && start.Format(dateLayout) != tc.want) {
			t.Errorf("%s: runStart = %s, %v; want %s, %v", tc.name, start.Format(dateLayout), ok, tc.want, tc.ok)
		}
	}
}
