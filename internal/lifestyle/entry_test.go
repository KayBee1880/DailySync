package lifestyle

import (
	"context"
	"strings"
	"testing"
	"time"
)

func fixedClock(s string) func() time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}

	return func() time.Time { return t }
}

func TestCheckWritableDate(t *testing.T) {
	svc := &Service{now: fixedClock("2026-12-18T23:30:00Z")}

	cases := []struct {
		date  string
		valid bool
	}{
		{"2026-12-18", true},
		{"2026-12-19", true},
		{"2026-12-20", false},
		{"2020-02-29", true},
		{"1900-01-01", true},
		{"1899-12-31", false},
	}

	for _, tc := range cases {
		day, err := parseDate(tc.date, "date")
		if err != nil {
			t.Fatalf("parseDate(%q): %v", tc.date, err)
		}

		err = svc.checkWritableDate(day)
		if (err == nil) != tc.valid {
			t.Errorf("checkWritableDate(%s) err = %v; want valid=%v", tc.date, err, tc.valid)
		}
	}
}

func TestParseDateRejectsBadInput(t *testing.T) {
	for _, in := range []string{"", "2026-02-30", "2026-13-01", "18-12-2026", "2026/12/18", "2026-12-18T00:00:00Z", "today"} {
		if _, err := parseDate(in, "date"); err == nil {
			t.Errorf("parseDate(%q) succeeded; want a validation error", in)
		}
	}
}

func TestNormalizeNote(t *testing.T) {
	if got, err := normalizeNote(nil); got != nil || err != nil {
		t.Errorf("nil note = %v, %v; want nil, nil", got, err)
	}
	if got, err := normalizeNote(strPtr("   ")); got != nil || err != nil {
		t.Errorf("blank note = %v, %v; want nil, nil", got, err)
	}
	if got, err := normalizeNote(strPtr("  felt great\nnew PB  ")); err != nil || got == nil || *got != "felt great\nnew PB" {
		t.Errorf("multi-line note = %v, %v; want trimmed with the newline kept", got, err)
	}
	if _, err := normalizeNote(strPtr(strings.Repeat("a", 1001))); err == nil {
		t.Error("1001-character note accepted; want a validation error")
	}
}

func TestPutEntryValidatesBeforeStore(t *testing.T) {
	svc := &Service{now: fixedClock("2026-12-18T12:00:00Z")}

	cases := []struct {
		name    string
		habitID string
		date    string
		note    *string
		wantErr error
	}{
		{"malformed habit id", "nope", "2026-12-18", nil, ErrNotFound},
		{"bad date", someHabitID, "2026-02-30", nil, &ValidationError{}},
		{"too far in future", someHabitID, "2026-12-25", nil, &ValidationError{}},
		{"note too long", someHabitID, "2026-12-18", strPtr(strings.Repeat("a", 1001)), &ValidationError{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := svc.PutEntry(context.Background(), someUserID, tc.habitID, tc.date, "5", tc.note)
			assertErrKind(t, err, tc.wantErr)
		})
	}
}

func TestListHabitEntriesValidatesRange(t *testing.T) {
	svc := &Service{}

	cases := []struct {
		name     string
		habitID  string
		from, to string
		wantErr  error
	}{
		{"malformed habit id", "nope", "2026-12-01", "2026-12-18", ErrNotFound},
		{"missing from", someHabitID, "", "2026-12-18", &ValidationError{}},
		{"missing to", someHabitID, "2026-12-01", "", &ValidationError{}},
		{"bad from", someHabitID, "2026-12-32", "2026-12-18", &ValidationError{}},
		{"to before from", someHabitID, "2026-12-18", "2026-12-01", &ValidationError{}},
		{"range too long", someHabitID, "2025-01-01", "2026-01-02", &ValidationError{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ListHabitEntries(context.Background(), someUserID, tc.habitID, tc.from, tc.to)
			assertErrKind(t, err, tc.wantErr)
		})
	}
}

func TestListDayEntriesAndDeleteEntryValidateInput(t *testing.T) {
	svc := &Service{}

	_, err := svc.ListDayEntries(context.Background(), someUserID, "")
	assertErrKind(t, err, &ValidationError{})

	_, err = svc.ListDayEntries(context.Background(), someUserID, "yesterday")
	assertErrKind(t, err, &ValidationError{})

	assertErrKind(t, svc.DeleteEntry(context.Background(), someUserID, "nope", "2026-12-18"), ErrNotFound)
	assertErrKind(t, svc.DeleteEntry(context.Background(), someUserID, someHabitID, "2026-12-99"), &ValidationError{})
}
