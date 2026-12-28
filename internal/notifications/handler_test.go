package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandlersRequireAuthenticatedUser(t *testing.T) {
	h := &Handler{}
	for name, handle := range map[string]http.HandlerFunc{"list": h.List, "mark read": h.MarkRead} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handle(rec, httptest.NewRequest(http.MethodGet, "/notifications", nil))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d; want 401 when no user is in the request context", rec.Code)
			}
		})
	}
}

func TestWriteErrorStatusCodes(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{&ValidationError{Message: "unread must be true or false"}, http.StatusBadRequest},
		{ErrNotFound, http.StatusNotFound},
		{errors.New("connection refused"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		writeError(rec, httptest.NewRequest(http.MethodGet, "/notifications", nil), tc.err)
		if rec.Code != tc.want {
			t.Errorf("%v: status = %d; want %d", tc.err, rec.Code, tc.want)
		}
	}
}

func TestListRejectsAnUnknownUnreadValue(t *testing.T) {
	_, err := (&Service{}).List(context.Background(), someUserID, "yes")
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError before any database call", err)
	}
}

func TestMarkReadRejectsAMalformedID(t *testing.T) {
	if err := (&Service{}).MarkRead(context.Background(), someUserID, "42"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v; want ErrNotFound before any database call", err)
	}
}

func TestNotificationResponseShape(t *testing.T) {
	readAt := time.Date(2026, time.December, 28, 18, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60))
	n := Notification{
		ID: "33333333-3333-3333-3333-333333333333", HabitID: someHabitID, Kind: KindStreakMilestone,
		StreakDays: 7, HabitName: "Pushups", AchievedOn: date(t, "2026-12-28"),
		CreatedAt: time.Date(2026, time.December, 28, 12, 0, 0, 0, time.UTC), ReadAt: &readAt,
	}

	raw, err := json.Marshal(toResponse(n))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	want := `{"id":"33333333-3333-3333-3333-333333333333","kind":"streak_milestone","habit_id":"` + someHabitID + `",` +
		`"habit_name":"Pushups","streak_days":7,"achieved_on":"2026-12-28","message":"7-day streak on Pushups",` +
		`"read":true,"read_at":"2026-12-28T23:00:00Z","created_at":"2026-12-28T12:00:00Z"}`
	if string(raw) != want {
		t.Fatalf("body =\n%s\nwant\n%s", raw, want)
	}

	n.ReadAt = nil
	raw, _ = json.Marshal(toResponse(n))
	var fields map[string]any
	json.Unmarshal(raw, &fields)
	if fields["read"] != false || fields["read_at"] != nil {
		t.Fatalf("unread notification = %s; want read false and read_at null", raw)
	}
}
