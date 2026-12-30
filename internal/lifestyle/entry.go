package lifestyle

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	dateLayout   = "2006-01-02"
	maxNoteRunes = 1000
	maxRangeDays = 366
)

var minEntryDate = time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC)

type Entry struct {
	ID        string
	HabitID   string
	Date      time.Time
	Value     string
	Note      *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type DayEntry struct {
	Entry
	HabitName  string
	MetricKind MetricKind
	Unit       *string
}

func (s *Service) PutEntry(ctx context.Context, userID, habitID, date, value string, note *string) (Entry, bool, error) {
	if !isUUID(habitID) {
		return Entry{}, false, ErrNotFound
	}

	day, err := parseDate(date, "date")
	if err != nil {
		return Entry{}, false, err
	}
	if err := s.checkWritableDate(day); err != nil {
		return Entry{}, false, err
	}

	normalizedNote, err := normalizeNote(note)
	if err != nil {
		return Entry{}, false, err
	}

	habit, err := s.store.getHabit(ctx, userID, habitID)
	if err != nil {
		return Entry{}, false, err
	}

	canonical, err := ParseValue(habit.MetricKind, value)
	if err != nil {
		return Entry{}, false, err
	}

	return s.store.upsertEntry(ctx, userID, habit, day, canonical, normalizedNote)
}

func (s *Service) ListHabitEntries(ctx context.Context, userID, habitID, from, to string) ([]Entry, error) {
	if !isUUID(habitID) {
		return nil, ErrNotFound
	}
	if from == "" || to == "" {
		return nil, &ValidationError{Message: "from and to query parameters are required (YYYY-MM-DD)"}
	}

	fromDate, err := parseDate(from, "from")
	if err != nil {
		return nil, err
	}
	toDate, err := parseDate(to, "to")
	if err != nil {
		return nil, err
	}
	if toDate.Before(fromDate) {
		return nil, &ValidationError{Message: "to must be on or after from"}
	}
	if toDate.Sub(fromDate) >= maxRangeDays*24*time.Hour {
		return nil, &ValidationError{Message: "date range must be at most 366 days"}
	}

	if _, err := s.store.getHabit(ctx, userID, habitID); err != nil {
		return nil, err
	}

	return s.store.listEntriesForHabit(ctx, userID, habitID, fromDate, toDate)
}

func (s *Service) ListDayEntries(ctx context.Context, userID, date string) ([]DayEntry, error) {
	if date == "" {
		return nil, &ValidationError{Message: "date query parameter is required (YYYY-MM-DD)"}
	}

	day, err := parseDate(date, "date")
	if err != nil {
		return nil, err
	}

	return s.store.listEntriesForDay(ctx, userID, day)
}

func (s *Service) RecentEntries(ctx context.Context, userID, habitID string, upTo time.Time, limit int) ([]Entry, error) {
	if !isUUID(habitID) {
		return nil, ErrNotFound
	}
	if limit <= 0 {
		return nil, fmt.Errorf("lifestyle: recent entries limit must be positive, got %d", limit)
	}

	return s.store.listRecentEntries(ctx, userID, habitID, upTo, limit)
}

func (s *Service) RecentEntriesForHabits(ctx context.Context, userID string, habitIDs []string, upTo time.Time, limit int) (map[string][]Entry, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("lifestyle: recent entries limit must be positive, got %d", limit)
	}

	ids := make([]string, 0, len(habitIDs))
	for _, id := range habitIDs {
		if isUUID(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return map[string][]Entry{}, nil
	}

	return s.store.listRecentEntriesForHabits(ctx, userID, ids, upTo, limit)
}

func (s *Service) DeleteEntry(ctx context.Context, userID, habitID, date string) error {
	if !isUUID(habitID) {
		return ErrNotFound
	}

	day, err := parseDate(date, "date")
	if err != nil {
		return err
	}

	return s.store.deleteEntry(ctx, userID, habitID, day)
}

func (s *Service) checkWritableDate(day time.Time) error {
	y, m, d := s.now().UTC().Date()
	latest := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)

	if day.After(latest) {
		return &ValidationError{Message: "date can't be more than one day in the future"}
	}
	if day.Before(minEntryDate) {
		return &ValidationError{Message: "date must be on or after 1900-01-01"}
	}

	return nil
}

func parseDate(raw, field string) (time.Time, error) {
	day, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, &ValidationError{Message: field + " must be a calendar date in YYYY-MM-DD format"}
	}

	return day, nil
}

func normalizeNote(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}

	note := strings.TrimSpace(*raw)
	if note == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(note) > maxNoteRunes {
		return nil, &ValidationError{Message: "note must be at most 1000 characters"}
	}

	return &note, nil
}
