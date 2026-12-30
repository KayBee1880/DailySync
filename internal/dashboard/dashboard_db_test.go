package dashboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/analytics"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/notifications"
)

type queryCounter struct {
	n atomic.Int64
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type dbFixture struct {
	t          *testing.T
	pool       *pgxpool.Pool
	queries    *queryCounter
	lifestyle  *lifestyle.Service
	goals      *goals.Service
	svc        *Service
	userID     string
	categoryID string
	today      time.Time
	habits     int
}

func newDBFixture(t *testing.T) *dbFixture {
	t.Helper()

	url := os.Getenv("DAILYSYNC_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set DAILYSYNC_TEST_DATABASE_URL to run the database tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	queries := &queryCounter{}
	cfg.ConnConfig.Tracer = queries

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	y, m, d := time.Now().UTC().Date()
	f := &dbFixture{t: t, pool: pool, queries: queries, today: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}

	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ('dashboard-' || gen_random_uuid() || '@example.test', 'x') RETURNING id`,
	).Scan(&f.userID); err != nil {
		pool.Close()
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM analytics_weekly_summaries WHERE user_id = $1`, f.userID)
		pool.Exec(ctx, `DELETE FROM analytics_monthly_summaries WHERE user_id = $1`, f.userID)
		pool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, f.userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.userID)
		pool.Close()
	})

	if err := pool.QueryRow(ctx,
		`INSERT INTO categories (user_id, name) VALUES ($1, 'Fitness') RETURNING id`, f.userID,
	).Scan(&f.categoryID); err != nil {
		t.Fatalf("insert category: %v", err)
	}

	f.lifestyle = lifestyle.NewService(pool)
	f.goals = goals.NewService(pool, f.lifestyle)
	f.svc = NewService(f.lifestyle, f.goals, analytics.NewService(pool, f.lifestyle), notifications.NewService(pool))

	return f
}

func (f *dbFixture) exec(sql string, args ...any) {
	f.t.Helper()

	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (f *dbFixture) addHabit() string {
	f.t.Helper()

	f.habits++
	var id string
	if err := f.pool.QueryRow(context.Background(),
		`INSERT INTO habits (user_id, category_id, name, metric_kind) VALUES ($1, $2, $3, 'count') RETURNING id`,
		f.userID, f.categoryID, fmt.Sprintf("Habit %02d", f.habits),
	).Scan(&id); err != nil {
		f.t.Fatalf("insert habit: %v", err)
	}

	return id
}

func (f *dbFixture) logDays(habitID string, fromDaysAgo, toDaysAgo int, value string) {
	f.t.Helper()

	f.exec(
		`INSERT INTO entries (user_id, habit_id, entry_date, value)
		 SELECT $1, $2, $3::date - g, $4::numeric FROM generate_series($5::int, $6::int) AS g`,
		f.userID, habitID, f.today, value, fromDaysAgo, toDaysAgo,
	)
}

func (f *dbFixture) setGoal(habitID string, comparison goals.Comparison, target string) {
	f.t.Helper()

	f.exec(`INSERT INTO goals (habit_id, user_id, comparison, target) VALUES ($1, $2, $3, $4::numeric)`,
		habitID, f.userID, string(comparison), target)
}

func (f *dbFixture) habitList() []lifestyle.Habit {
	f.t.Helper()

	habits, err := f.lifestyle.ListHabits(context.Background(), f.userID, "")
	if err != nil {
		f.t.Fatalf("list habits: %v", err)
	}

	return habits
}

func (f *dbFixture) dashboard() (Dashboard, int64) {
	f.t.Helper()

	f.queries.n.Store(0)
	d, err := f.svc.Get(context.Background(), f.userID, f.today.Format(dateLayout))
	if err != nil {
		f.t.Fatalf("dashboard: %v", err)
	}

	return d, f.queries.n.Load()
}

func TestBatchedStreaksMatchSingleStreaks(t *testing.T) {
	f := newDBFixture(t)

	long := f.addHabit()
	f.logDays(long, 0, 74, "1")

	exactlyBatch := f.addHabit()
	f.logDays(exactlyBatch, 0, 59, "1")

	untilYesterday := f.addHabit()
	f.logDays(untilYesterday, 1, 5, "1")

	missedToday := f.addHabit()
	f.setGoal(missedToday, goals.AtLeast, "5")
	f.logDays(missedToday, 0, 0, "3")
	f.logDays(missedToday, 1, 3, "6")
	f.logDays(missedToday, 5, 9, "6")

	brokenByValue := f.addHabit()
	f.setGoal(brokenByValue, goals.AtMost, "2")
	f.logDays(brokenByValue, 0, 9, "1")
	f.logDays(brokenByValue, 10, 10, "4")
	f.logDays(brokenByValue, 11, 30, "1")

	never := f.addHabit()

	batched, err := f.goals.StreaksOn(context.Background(), f.userID, f.habitList(), f.today)
	if err != nil {
		t.Fatalf("StreaksOn: %v", err)
	}

	want := map[string]int{long: 75, exactlyBatch: 60, untilYesterday: 5, missedToday: 3, brokenByValue: 10, never: 0}
	if len(batched) != len(want) {
		t.Fatalf("batched streaks = %d; want %d", len(batched), len(want))
	}

	for id, current := range want {
		single, err := f.goals.StreakOn(context.Background(), f.userID, id, f.today)
		if err != nil {
			t.Fatalf("StreakOn(%s): %v", id, err)
		}

		if !reflect.DeepEqual(batched[id], single) {
			t.Errorf("habit %s: batched %+v; single %+v", id, batched[id], single)
		}
		if batched[id].Current != current {
			t.Errorf("habit %s: current = %d; want %d", id, batched[id].Current, current)
		}
	}

	if v := batched[missedToday].TodayValue; v == nil || *v != "3.00" || batched[missedToday].DoneToday {
		t.Errorf("missedToday: today value %v, done %v; want 3.00 and not done", v, batched[missedToday].DoneToday)
	}
	if batched[untilYesterday].TodayValue != nil {
		t.Errorf("untilYesterday: today value = %v; want none", *batched[untilYesterday].TodayValue)
	}
}

func TestDashboardQueryCountStaysFixed(t *testing.T) {
	f := newDBFixture(t)

	var first string
	for i := 0; i < 3; i++ {
		id := f.addHabit()
		if i == 0 {
			first = id
		}
		f.logDays(id, 0, 4, "1")
	}
	f.setGoal(first, goals.AtLeast, "1")

	three, queriesForThree := f.dashboard()
	if len(three.Habits) != 3 {
		t.Fatalf("habits = %d; want 3", len(three.Habits))
	}
	if queriesForThree != 7 {
		t.Fatalf("queries for 3 habits = %d; want 7", queriesForThree)
	}

	for i := 0; i < 17; i++ {
		f.logDays(f.addHabit(), 0, 4, "1")
	}

	twenty, queriesForTwenty := f.dashboard()
	if len(twenty.Habits) != 20 {
		t.Fatalf("habits = %d; want 20", len(twenty.Habits))
	}
	if queriesForTwenty != queriesForThree {
		t.Fatalf("queries for 20 habits = %d; want %d, the same as for 3", queriesForTwenty, queriesForThree)
	}

	f.logDays(first, 5, 74, "1")

	withLong, queriesWithLong := f.dashboard()
	if queriesWithLong != queriesForThree+1 {
		t.Fatalf("queries with one 75-day streak = %d; want %d, one extra page for that habit", queriesWithLong, queriesForThree+1)
	}
	for _, s := range withLong.Habits {
		if s.Habit.ID == first && s.Streak.Current != 75 {
			t.Fatalf("long streak = %d; want 75", s.Streak.Current)
		}
	}
}

func TestDashboardReadsCurrentPeriodsAndUnreadCount(t *testing.T) {
	f := newDBFixture(t)

	tracked := f.addHabit()
	quiet := f.addHabit()
	f.logDays(tracked, 0, 0, "5")

	weekStart := f.today.AddDate(0, 0, -((int(f.today.Weekday()) + 6) % 7))
	monthStart := time.Date(f.today.Year(), f.today.Month(), 1, 0, 0, 0, 0, time.UTC)
	f.exec(`INSERT INTO analytics_weekly_summaries (habit_id, week_start, user_id, days_logged, total) VALUES ($1, $2, $3, 2, 9)`,
		tracked, weekStart, f.userID)
	f.exec(`INSERT INTO analytics_weekly_summaries (habit_id, week_start, user_id, days_logged, total) VALUES ($1, $2, $3, 7, 70)`,
		tracked, weekStart.AddDate(0, 0, -7), f.userID)
	f.exec(`INSERT INTO analytics_monthly_summaries (habit_id, month_start, user_id, days_logged, days_met, total) VALUES ($1, $2, $3, 4, 3, 18)`,
		tracked, monthStart, f.userID)

	for _, read := range []bool{false, false, true} {
		f.exec(`INSERT INTO notifications (user_id, habit_id, kind, streak_days, habit_name, achieved_on, read_at)
			VALUES ($1, $2, 'streak_milestone', 7, 'Habit 01', $3, CASE WHEN $4 THEN now() END)`,
			f.userID, tracked, f.today, read)
	}

	d, _ := f.dashboard()

	if d.UnreadNotifications != 2 {
		t.Fatalf("unread = %d; want 2", d.UnreadNotifications)
	}
	if len(d.Habits) != 2 || d.Habits[0].Habit.ID != tracked || d.Habits[1].Habit.ID != quiet {
		t.Fatalf("habits = %+v; want tracked then quiet", d.Habits)
	}

	got := d.Habits[0]
	if got.Category.Name != "Fitness" {
		t.Errorf("category = %q; want Fitness", got.Category.Name)
	}
	if v := got.Streak.TodayValue; v == nil || *v != "5.00" {
		t.Errorf("today value = %v; want 5.00", v)
	}
	if w := got.Periods.Week; !w.Start.Equal(weekStart) || w.DaysLogged != 2 || w.Total != "9.00" || w.Average == nil || *w.Average != "4.50" {
		t.Errorf("week = %+v; want this week's row only", w)
	}
	if m := got.Periods.Month; !m.Start.Equal(monthStart) || m.DaysLogged != 4 || m.DaysMet != 3 || m.Total != "18.00" || m.Average == nil || *m.Average != "4.50" {
		t.Errorf("month = %+v", m)
	}

	empty := d.Habits[1].Periods
	if !empty.Week.Start.Equal(weekStart) || empty.Week.DaysLogged != 0 || empty.Week.Total != "0" || empty.Week.Average != nil {
		t.Errorf("quiet week = %+v; want zeros", empty.Week)
	}
	if !empty.Month.Start.Equal(monthStart) || empty.Month.DaysLogged != 0 || empty.Month.Total != "0" {
		t.Errorf("quiet month = %+v; want zeros", empty.Month)
	}
}

func TestDashboardRejectsTodayFarFromServerDate(t *testing.T) {
	f := newDBFixture(t)

	_, err := f.svc.Get(context.Background(), f.userID, f.today.AddDate(0, 0, -5).Format(dateLayout))

	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError", err)
	}
}
