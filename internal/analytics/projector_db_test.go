package analytics

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/failure"
	"dailysync/internal/platform/metrics"
	"dailysync/internal/platform/outbox"
)

type dbFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	p        *Projector
	userID   string
	habitID  string
	sequence int64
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

	f := &dbFixture{t: t, pool: pool, p: NewProjector(pool, nil), userID: newUUID(t), habitID: newUUID(t)}
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM analytics_daily_values WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM analytics_weekly_summaries WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM analytics_day_versions WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM analytics_deleted_habits WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM analytics_goals WHERE habit_id = $1`, f.habitID)
		pool.Exec(ctx, `DELETE FROM analytics_monthly_summaries WHERE habit_id = $1`, f.habitID)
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

func (f *dbFixture) next() int64 {
	f.sequence++
	return f.sequence
}

func (f *dbFixture) event(eventType string, data any) []byte {
	f.t.Helper()

	return f.eventAt(f.next(), eventType, data)
}

func (f *dbFixture) eventAt(sequence int64, eventType string, data any) []byte {
	f.t.Helper()

	payload, err := json.Marshal(data)
	if err != nil {
		f.t.Fatalf("marshal: %v", err)
	}

	id := newUUID(f.t)
	f.eventIDs = append(f.eventIDs, id)

	value, err := outbox.Envelope(outbox.Event{ID: sequence, EventID: id, EventType: eventType, Payload: payload, CreatedAt: time.Now()})
	if err != nil {
		f.t.Fatalf("envelope: %v", err)
	}

	return value
}

func (f *dbFixture) logged(day, value string) []byte {
	return f.loggedAt(f.next(), day, value)
}

func (f *dbFixture) loggedAt(sequence int64, day, value string) []byte {
	return f.eventAt(sequence, lifestyle.EventEntryLogged, lifestyle.EntryLogged{
		UserID: f.userID, HabitID: f.habitID, EntryID: newUUID(f.t), MetricKind: lifestyle.MetricCount,
		Date: day, Value: json.Number(value), Created: true,
	})
}

func (f *dbFixture) deleted(day string) []byte {
	return f.event(lifestyle.EventEntryDeleted, lifestyle.EntryDeleted{
		UserID: f.userID, HabitID: f.habitID, EntryID: newUUID(f.t), Date: day,
	})
}

func (f *dbFixture) handle(value []byte) {
	f.t.Helper()

	if err := f.p.Handle(context.Background(), value); err != nil {
		f.t.Fatalf("Handle: %v", err)
	}
}

func (f *dbFixture) habitDeleted() []byte {
	return f.event(lifestyle.EventHabitDeleted, lifestyle.HabitDeleted{UserID: f.userID, HabitID: f.habitID})
}

func (f *dbFixture) goalSet(comparison goals.Comparison, target string) []byte {
	return f.event(goals.EventGoalSet, goals.GoalSet{
		UserID: f.userID, HabitID: f.habitID, Comparison: comparison, Target: json.Number(target),
	})
}

func (f *dbFixture) goalCleared() []byte {
	return f.event(goals.EventGoalCleared, goals.GoalCleared{UserID: f.userID, HabitID: f.habitID})
}

func (f *dbFixture) months(from, to string) []Month {
	f.t.Helper()

	first, err := time.Parse(monthLayout, from)
	if err != nil {
		f.t.Fatalf("bad month %q: %v", from, err)
	}
	last, err := time.Parse(monthLayout, to)
	if err != nil {
		f.t.Fatalf("bad month %q: %v", to, err)
	}

	months, err := (&store{pool: f.pool}).listMonths(context.Background(), f.userID, f.habitID, first, last)
	if err != nil {
		f.t.Fatalf("listMonths: %v", err)
	}

	return months
}

func (f *dbFixture) month(m string) string {
	f.t.Helper()

	months := f.months(m, m)
	if len(months) == 0 {
		return m + " none"
	}

	return fmt.Sprintf("%s logged=%d met=%d total=%s", m, months[0].DaysLogged, months[0].DaysMet, months[0].Total)
}

func (f *dbFixture) assertMonth(m, want string) {
	f.t.Helper()

	if got := f.month(m); got != m+" "+want {
		f.t.Fatalf("month = %s; want %s %s", got, m, want)
	}
}

func (f *dbFixture) count(query string, args ...any) int {
	f.t.Helper()

	var n int
	if err := f.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		f.t.Fatalf("count: %v", err)
	}

	return n
}

func (f *dbFixture) dailyValues() int {
	return f.count(`SELECT count(*) FROM analytics_daily_values WHERE habit_id = $1`, f.habitID)
}

func (f *dbFixture) processed(eventID string) bool {
	return f.count(`SELECT count(*) FROM processed_events WHERE consumer = $1 AND event_id::text = $2`, consumerName, eventID) == 1
}

func (f *dbFixture) weeks(from, to string) []Week {
	f.t.Helper()

	weeks, err := (&store{pool: f.pool}).listWeeks(context.Background(), f.userID, f.habitID, date(f.t, from), date(f.t, to))
	if err != nil {
		f.t.Fatalf("listWeeks: %v", err)
	}

	return weeks
}

func (f *dbFixture) assertWeek(w Week, start string, days int, total, average string) {
	f.t.Helper()

	got := fmt.Sprintf("%s days=%d total=%s average=%s", w.Start.Format(dateLayout), w.DaysLogged, w.Total, *w.Average)
	want := fmt.Sprintf("%s days=%d total=%s average=%s", start, days, total, average)
	if got != want {
		f.t.Fatalf("week = %s; want %s", got, want)
	}
}

func TestProjectorAppliesEachEventOnce(t *testing.T) {
	f := newDBFixture(t)

	first := f.logged("2026-12-21", "20")
	f.handle(first)
	f.handle(f.logged("2026-12-21", "30"))
	f.handle(first)

	weeks := f.weeks("2026-12-21", "2026-12-21")
	if len(weeks) != 1 {
		t.Fatalf("got %d weeks; want 1", len(weeks))
	}
	f.assertWeek(weeks[0], "2026-12-21", 1, "30.00", "30.00")
}

func TestProjectorKeepsWeeklySummariesInStep(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-12-21", "30"))
	f.handle(f.logged("2026-12-22", "10"))
	f.handle(f.logged("2026-12-23", "12"))
	f.handle(f.logged("2026-12-28", "5"))

	weeks := f.weeks("2026-12-21", "2026-12-28")
	if len(weeks) != 2 {
		t.Fatalf("got %d weeks; want 2", len(weeks))
	}
	f.assertWeek(weeks[0], "2026-12-21", 3, "52.00", "17.33")
	f.assertWeek(weeks[1], "2026-12-28", 1, "5.00", "5.00")

	f.handle(f.logged("2026-12-23", "0"))
	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 3, "40.00", "13.33")

	f.handle(f.deleted("2026-12-23"))
	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 2, "40.00", "20.00")

	f.handle(f.deleted("2026-12-28"))
	if weeks := f.weeks("2026-12-28", "2026-12-28"); len(weeks) != 0 {
		t.Fatalf("week of 2026-12-28 still has a summary after its only entry was deleted: %+v", weeks)
	}
}

func TestProjectorRemovesADeletedHabit(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-12-21", "3"))
	f.handle(f.logged("2026-12-29", "4"))
	f.handle(f.habitDeleted())

	if weeks := f.weeks("2026-12-21", "2026-12-28"); len(weeks) != 0 {
		t.Fatalf("deleted habit still has %d weekly summaries", len(weeks))
	}
	if days := f.dailyValues(); days != 0 {
		t.Fatalf("deleted habit still has %d daily values", days)
	}
}

func TestProjectorSkipsAReplayOlderThanADelete(t *testing.T) {
	f := newDBFixture(t)

	deadLettered := f.logged("2026-12-21", "5")
	deadLetteredID := f.eventIDs[len(f.eventIDs)-1]
	f.handle(f.deleted("2026-12-21"))
	f.handle(deadLettered)

	if days := f.dailyValues(); days != 0 {
		t.Fatalf("the replayed entry brought back %d deleted day(s)", days)
	}
	if weeks := f.weeks("2026-12-21", "2026-12-21"); len(weeks) != 0 {
		t.Fatalf("the replayed entry brought back the deleted week: %+v", weeks)
	}
	if !f.processed(deadLetteredID) {
		t.Fatal("the stale event was not recorded as processed; every later replay would check it again")
	}
}

func TestProjectorSkipsAReplayOlderThanTheCurrentValue(t *testing.T) {
	f := newDBFixture(t)

	deadLettered := f.logged("2026-12-21", "5")
	f.handle(f.logged("2026-12-21", "7"))
	f.handle(deadLettered)

	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 1, "7.00", "7.00")
}

func TestProjectorAppliesANewerEntryAfterADelete(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-12-21", "5"))
	f.handle(f.deleted("2026-12-21"))
	f.handle(f.logged("2026-12-21", "9"))

	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 1, "9.00", "9.00")
}

func TestProjectorIgnoresReplaysForADeletedHabit(t *testing.T) {
	f := newDBFixture(t)

	deadLettered := f.logged("2026-12-21", "5")
	f.handle(f.logged("2026-12-22", "6"))
	f.handle(f.habitDeleted())
	f.handle(deadLettered)
	f.handle(f.loggedAt(0, "2026-12-23", "1"))

	if days := f.dailyValues(); days != 0 {
		t.Fatalf("replays brought back %d day(s) of a deleted habit", days)
	}
	if weeks := f.weeks("2026-12-21", "2026-12-21"); len(weeks) != 0 {
		t.Fatalf("replays brought back weeks of a deleted habit: %+v", weeks)
	}
	if n := f.count(`SELECT count(*) FROM analytics_day_versions WHERE habit_id = $1`, f.habitID); n != 0 {
		t.Fatalf("deleted habit still has %d day version(s); the tombstone makes them unnecessary", n)
	}
}

func TestProjectorTreatsEventsWithoutASequenceAsOldest(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.loggedAt(0, "2026-12-21", "5"))
	f.handle(f.loggedAt(0, "2026-12-21", "6"))
	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 1, "6.00", "6.00")

	f.handle(f.logged("2026-12-21", "8"))
	f.handle(f.loggedAt(0, "2026-12-21", "3"))
	f.assertWeek(f.weeks("2026-12-21", "2026-12-21")[0], "2026-12-21", 1, "8.00", "8.00")
}

func TestProjectorReportsEventsTheDatabaseRejectsAsPermanent(t *testing.T) {
	f := newDBFixture(t)

	bad := f.event(lifestyle.EventEntryLogged, lifestyle.EntryLogged{
		UserID: f.userID, HabitID: "not-a-uuid", Date: "2026-12-21", Value: "1",
	})

	err := f.p.Handle(context.Background(), bad)
	if !failure.IsPermanent(err) {
		t.Fatalf("Handle: %v; want a permanent error, so the event is dead-lettered instead of retried", err)
	}

	var processed int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM processed_events WHERE consumer = $1 AND event_id::text = $2`, consumerName, f.eventIDs[0],
	).Scan(&processed); err != nil {
		t.Fatalf("count processed: %v", err)
	}
	if processed != 0 {
		t.Fatal("the rejected event was recorded as processed; a replay after a fix would be skipped as a duplicate")
	}
}

func TestProjectorCountsDaysMetAgainstTheGoal(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-12-01", "3"))
	f.handle(f.logged("2026-12-02", "0"))
	f.handle(f.logged("2026-12-03", "8"))
	f.assertMonth("2026-12", "logged=3 met=2 total=11.00")

	f.handle(f.goalSet(goals.AtLeast, "5"))
	f.assertMonth("2026-12", "logged=3 met=1 total=11.00")

	f.handle(f.goalSet(goals.AtMost, "3"))
	f.assertMonth("2026-12", "logged=3 met=2 total=11.00")

	f.handle(f.goalCleared())
	f.assertMonth("2026-12", "logged=3 met=2 total=11.00")
	if n := f.count(`SELECT count(*) FROM analytics_goals WHERE habit_id = $1 AND comparison IS NULL`, f.habitID); n != 1 {
		t.Fatalf("cleared goal left %d tombstone row(s); want 1, so an older GoalSet replay can't win", n)
	}
}

func TestProjectorRecountsEveryMonthWhenTheGoalChanges(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-11-30", "6"))
	f.handle(f.logged("2026-12-01", "4"))
	f.handle(f.goalSet(goals.AtLeast, "5"))

	f.assertMonth("2026-11", "logged=1 met=1 total=6.00")
	f.assertMonth("2026-12", "logged=1 met=0 total=4.00")
}

func TestProjectorKeepsMonthlySummariesInStep(t *testing.T) {
	f := newDBFixture(t)

	f.handle(f.logged("2026-12-01", "5"))
	f.handle(f.logged("2026-12-31", "7"))
	f.handle(f.logged("2027-01-01", "2"))
	f.assertMonth("2026-12", "logged=2 met=2 total=12.00")
	f.assertMonth("2027-01", "logged=1 met=1 total=2.00")

	f.handle(f.logged("2026-12-31", "1"))
	f.assertMonth("2026-12", "logged=2 met=2 total=6.00")

	f.handle(f.deleted("2027-01-01"))
	f.assertMonth("2027-01", "none")
	f.assertMonth("2026-12", "logged=2 met=2 total=6.00")
}

func TestProjectorGoalAndEntryOrderDoesNotMatter(t *testing.T) {
	entriesFirst := newDBFixture(t)
	entriesFirst.handle(entriesFirst.logged("2026-12-01", "6"))
	entriesFirst.handle(entriesFirst.logged("2026-12-02", "2"))
	entriesFirst.handle(entriesFirst.goalSet(goals.AtLeast, "5"))

	goalFirst := newDBFixture(t)
	goalFirst.handle(goalFirst.goalSet(goals.AtLeast, "5"))
	goalFirst.handle(goalFirst.logged("2026-12-01", "6"))
	goalFirst.handle(goalFirst.logged("2026-12-02", "2"))

	a, b := entriesFirst.month("2026-12"), goalFirst.month("2026-12")
	if a != b || a != "2026-12 logged=2 met=1 total=8.00" {
		t.Fatalf("entries first: %s; goal first: %s; want both logged=2 met=1 total=8.00", a, b)
	}
}

func TestProjectorSkipsAStaleGoalEvent(t *testing.T) {
	f := newDBFixture(t)

	deadLettered := f.goalSet(goals.AtLeast, "9")
	f.handle(f.goalSet(goals.AtLeast, "2"))
	f.handle(f.logged("2026-12-01", "5"))
	f.handle(deadLettered)

	f.assertMonth("2026-12", "logged=1 met=1 total=5.00")
	if n := f.count(`SELECT count(*) FROM analytics_goals WHERE habit_id = $1 AND target = 2`, f.habitID); n != 1 {
		t.Fatal("the replayed older goal replaced the newer one")
	}
}

func TestProjectorRemovesADeletedHabitsGoalAndMonths(t *testing.T) {
	f := newDBFixture(t)

	deadLettered := f.goalSet(goals.AtLeast, "1")
	f.handle(f.logged("2026-12-01", "5"))
	f.handle(f.goalSet(goals.AtLeast, "3"))
	f.handle(f.habitDeleted())
	f.handle(deadLettered)

	if months := f.months("2026-12", "2026-12"); len(months) != 0 {
		t.Fatalf("deleted habit still has monthly summaries: %+v", months)
	}
	if n := f.count(`SELECT count(*) FROM analytics_goals WHERE habit_id = $1`, f.habitID); n != 0 {
		t.Fatalf("deleted habit still has %d goal row(s)", n)
	}
}

func TestProjectorCountsEachOutcome(t *testing.T) {
	f := newDBFixture(t)
	reg := prometheus.NewRegistry()
	f.p = NewProjector(f.pool, metrics.NewEventMetrics(reg, consumerName))

	older := f.logged("2026-12-21", "5")
	newer := f.logged("2026-12-21", "7")
	f.handle(newer)
	f.handle(newer)
	f.handle(older)
	f.handle(f.habitDeleted())
	f.handle(f.logged("2026-12-22", "3"))

	want := map[[2]string]float64{
		{lifestyle.EventEntryLogged, "applied"}:                1,
		{lifestyle.EventEntryLogged, metrics.OutcomeDuplicate}: 1,
		{lifestyle.EventEntryLogged, "stale"}:                  1,
		{lifestyle.EventHabitDeleted, "applied"}:               1,
		{lifestyle.EventEntryLogged, "habit_gone"}:             1,
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	got := map[[2]string]float64{}
	var ages uint64
	for _, mf := range families {
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			switch mf.GetName() {
			case "dailysync_events_handled_total":
				if v := m.GetCounter().GetValue(); v > 0 {
					got[[2]string{labels["event_type"], labels["outcome"]}] = v
				}
			case "dailysync_event_age_seconds":
				ages = m.GetHistogram().GetSampleCount()
			}
		}
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outcomes = %v; want %v", got, want)
	}
	if ages != 4 {
		t.Fatalf("event ages observed = %d; want 4, every outcome but the duplicate", ages)
	}
}
