package notifications

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/outbox"
)

type dbFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	streaks  *fakeStreaks
	p        *Projector
	svc      *Service
	userID   string
	habitID  string
	eventIDs []string
}

func newDBFixture(t *testing.T) *dbFixture {
	t.Helper()

	url := os.Getenv("DAILYSYNC_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set DAILYSYNC_TEST_DATABASE_URL to run the database tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	streaks := &fakeStreaks{}
	f := &dbFixture{
		t:       t,
		pool:    pool,
		streaks: streaks,
		p:       NewProjector(pool, streaks, &fakeHabits{name: "Pushups"}, nil),
		svc:     NewService(pool),
		userID:  newUUID(t),
		habitID: newUUID(t),
	}
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM notifications WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM processed_events WHERE consumer = $1 AND event_id::text = ANY($2)`, consumerName, f.eventIDs)
		pool.Close()
	})

	return f
}

func newUUID(t *testing.T) string {
	t.Helper()

	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("random: %v", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (f *dbFixture) event(eventType string, occurred time.Time, data any) []byte {
	f.t.Helper()

	payload, err := json.Marshal(data)
	if err != nil {
		f.t.Fatalf("marshal: %v", err)
	}

	id := newUUID(f.t)
	f.eventIDs = append(f.eventIDs, id)

	value, err := outbox.Envelope(outbox.Event{EventID: id, EventType: eventType, Payload: payload, CreatedAt: occurred})
	if err != nil {
		f.t.Fatalf("envelope: %v", err)
	}

	return value
}

func (f *dbFixture) logged(occurred time.Time, day string) []byte {
	return f.event(lifestyle.EventEntryLogged, occurred, lifestyle.EntryLogged{
		UserID: f.userID, HabitID: f.habitID, EntryID: newUUID(f.t), MetricKind: lifestyle.MetricCount,
		Date: day, Value: "1", Created: true,
	})
}

func (f *dbFixture) handle(value []byte, streak int, done bool) {
	f.t.Helper()

	f.streaks.current, f.streaks.done = streak, done
	if err := f.p.Handle(context.Background(), value); err != nil {
		f.t.Fatalf("Handle: %v", err)
	}
}

func (f *dbFixture) list(unread string) []Notification {
	f.t.Helper()

	list, err := f.svc.List(context.Background(), f.userID, unread)
	if err != nil {
		f.t.Fatalf("List: %v", err)
	}

	return list
}

func (f *dbFixture) awards() string {
	f.t.Helper()

	list := f.list("")
	out := ""
	for i := len(list) - 1; i >= 0; i-- {
		out += fmt.Sprintf("%d@%s ", list[i].StreakDays, list[i].AchievedOn.Format(dateLayout))
	}

	return out
}

func at(day string, hour int) time.Time {
	d, _ := time.Parse(dateLayout, day)
	return d.Add(time.Duration(hour) * time.Hour)
}

func TestProjectorAwardsAMilestoneOnce(t *testing.T) {
	f := newDBFixture(t)

	first := f.logged(at("2026-12-28", 15), "2026-12-28")
	f.handle(first, 3, true)
	f.handle(first, 3, true)
	f.handle(f.logged(at("2026-12-28", 16), "2026-12-28"), 3, true)

	if got := f.awards(); got != "3@2026-12-28 " {
		t.Fatalf("awards = %q; want one 3-day award, despite a duplicate and a replaced entry", got)
	}
	if got := f.list("")[0]; got.HabitName != "Pushups" || got.Message() != "3-day streak on Pushups" || got.ReadAt != nil {
		t.Fatalf("notification = %+v; want Pushups, the message, and unread", got)
	}
	if got := f.streaks.days[0].Format(dateLayout); got != "2026-12-28" {
		t.Fatalf("streak asked for %s; want the event's day", got)
	}
}

func TestProjectorDoesNotRepeatAMilestoneWhenTheRunGrowsBackwards(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged(at("2026-12-28", 9), "2026-12-21"), 8, true)
	f.handle(f.logged(at("2026-12-28", 10), "2026-12-20"), 9, true)

	if got := f.awards(); got != "7@2026-12-27 " {
		t.Fatalf("awards = %q; want only 7 (the highest reached), once, achieved on the run's 7th day", got)
	}
}

func TestProjectorAwardsAgainAfterABreak(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged(at("2026-12-10", 12), "2026-12-10"), 3, true)
	f.handle(f.logged(at("2026-12-28", 12), "2026-12-28"), 3, true)

	if got := f.awards(); got != "3@2026-12-10 3@2026-12-28 " {
		t.Fatalf("awards = %q; want a new 3-day award for the new run", got)
	}
}

func TestProjectorIgnoresShortStreaks(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged(at("2026-12-28", 12), "2026-12-28"), 2, true)

	if got := f.awards(); got != "" {
		t.Fatalf("awards = %q; want none below 3 days", got)
	}
}

func TestProjectorSkipsAHabitThatNoLongerExists(t *testing.T) {
	f := newDBFixture(t)
	f.streaks.err = goals.ErrNotFound

	if err := f.p.Handle(context.Background(), f.logged(at("2026-12-28", 12), "2026-12-28")); err != nil {
		t.Fatalf("Handle: %v; a deleted habit must be skipped, not retried", err)
	}

	var processed int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM processed_events WHERE consumer = $1 AND event_id = $2`, consumerName, f.eventIDs[0],
	).Scan(&processed); err != nil {
		t.Fatalf("count: %v", err)
	}
	if processed != 1 || f.awards() != "" {
		t.Fatalf("processed = %d, awards = %q; want the event marked done with nothing created", processed, f.awards())
	}
}

func TestProjectorRemovesADeletedHabitsNotifications(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged(at("2026-12-28", 12), "2026-12-28"), 7, true)
	f.handle(f.event(lifestyle.EventHabitDeleted, at("2026-12-28", 13), lifestyle.HabitDeleted{UserID: f.userID, HabitID: f.habitID}), 0, false)

	if got := f.awards(); got != "" {
		t.Fatalf("awards = %q; want none after the habit was deleted", got)
	}
}

func TestMarkReadIsPerUserAndRepeatable(t *testing.T) {
	f := newDBFixture(t)
	ctx := context.Background()

	f.handle(f.logged(at("2026-12-28", 12), "2026-12-28"), 3, true)
	id := f.list("true")[0].ID

	if err := f.svc.MarkRead(ctx, newUUID(t), id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another user's MarkRead: err = %v; want ErrNotFound", err)
	}
	if len(f.list("true")) != 1 {
		t.Fatal("another user's MarkRead changed the notification")
	}

	if err := f.svc.MarkRead(ctx, f.userID, id); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	firstRead := *f.list("")[0].ReadAt

	if err := f.svc.MarkRead(ctx, f.userID, id); err != nil {
		t.Fatalf("second MarkRead: %v; marking read again must succeed", err)
	}
	if again := *f.list("")[0].ReadAt; !again.Equal(firstRead) {
		t.Fatalf("read_at moved from %s to %s; the first read time must be kept", firstRead, again)
	}
	if unread := f.list("true"); len(unread) != 0 {
		t.Fatalf("unread = %d; want 0 after marking read", len(unread))
	}
}
