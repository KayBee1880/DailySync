<div align="center">

# DailySync

**A lifestyle-tracking app backed by a production-inspired, event-driven Go backend.**

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)](docker-compose.yml)
[![Status](https://img.shields.io/badge/status-early%20development-yellow)](#roadmap)

</div>

---

Users record daily activities — habits, workouts, sleep, mood, hydration, and
more — and get streaks, goal progress, and summary dashboards back. The
lifestyle product is the point; the distributed backend exists to make it
reliable, scalable, and observable at the scale a real product would need.

## Engineering approach

This isn't built as fast as possible — it's built in deliberate,
reviewable milestones, each with its reasoning documented before the code:

- **Modular monolith first.** Package boundaries (`auth`, `lifestyle`,
  `goals`) are drawn along the seams a future service split would use, but
  no service is actually split out without a concrete driver — independent
  scaling, an async workflow, or fault isolation. No microservices for their
  own sake.
- **Event-driven where it earns its complexity.** Kafka and the
  transactional outbox arrived in Milestone 6, right before the first real
  consumer (the analytics worker), not up front as a resume-driven default.
- **Decisions are recorded, not just made.** Every non-trivial technical
  choice — and what was rejected instead, and why — is logged as it happens.
  See [Architecture Decision Records](docs/adr/).
- **No manufactured metrics.** Performance claims only ship with a
  repeatable benchmark attached, once there's something real to measure.

## Architecture

A Go API service (`cmd/api`) with internal packages split by domain, one
Postgres database, a separate outbox relay (`cmd/outbox-relay`) that
publishes events to Kafka, and two workers that consume them independently:
analytics (`cmd/analytics-worker`) and notifications
(`cmd/notification-worker`). An event a worker can't process goes to that
worker's dead-letter topic, and `cmd/dlq` lists and replays them. Every
event carries a sequence number, so a late replay can't undo a newer
change. The API never talks to Kafka directly.

```mermaid
flowchart LR
    Client["Client app"] -->|REST/JSON| API["Go API service<br/>(auth · lifestyle · goals · analytics ·<br/>notifications · dashboard)"]
    API -->|data + outbox rows,<br/>one transaction| PG[("PostgreSQL")]
    Relay["Outbox relay"] -->|poll, mark sent| PG
    Relay -->|events| Kafka[["Kafka"]]
    Kafka -->|events| Worker["Analytics worker"]
    Worker -->|weekly summaries| PG
    Kafka -->|events| Notify["Notification worker"]
    Notify -->|streak notifications| PG
    Worker -.failed events.-> DLQ[["Dead-letter topics"]]
    Notify -.failed events.-> DLQ
```

Full current-state and target-state diagrams: [docs/diagrams/architecture.md](docs/diagrams/architecture.md).

## Tech stack

| Layer | Choice | Why |
|---|---|---|
| Language | Go | Explicit error handling and goroutines fit the concurrent worker/consumer code later milestones need |
| Database | PostgreSQL (via [pgx](https://github.com/jackc/pgx)) | Strong consistency for user-owned records; native driver over `database/sql` since there's no plan to swap databases |
| Migrations | [golang-migrate](https://github.com/golang-migrate/migrate) | Plain paired up/down SQL files, applied explicitly rather than on app startup |
| Auth | Argon2id + opaque session tokens | Memory-hard password hashing; DB-backed sessions (stored hashed) so logout revokes immediately, with no signing keys to manage |
| Events | Kafka (KRaft) via [franz-go](https://github.com/twmb/franz-go), transactional outbox | Events are written in the same transaction as the data, so the database and the event stream can't disagree; pure-Go client with an idempotent producer |
| Observability | Prometheus, Grafana, `log/slog` | Metrics pulled from every process, a dashboard provisioned from the repo, and structured logs with request IDs |
| Local dev | Docker Compose | Postgres and a single-node Kafka, one command; Prometheus and Grafana behind a profile |

## Roadmap

- [x] **1. Product & domain modeling**
- [x] **2. Repo scaffold + service boundaries**
- [x] **3. Auth + user isolation**
- [x] **4. Core entry workflow (categories → habits → entries)**
- [x] **5. Goals + streak calculation**
- [x] **6. Kafka + transactional outbox**
- [x] **7. Analytics + notification consumers**
- [x] **8. Retry handling, idempotency, dead-letter queues**
- [x] **9. Dashboards + derived summaries**
- [ ] 10. Observability, benchmarking, failure testing, deployment automation *(in progress: observability done; benchmarks and failure drills next, then containers and CI)*

## Getting started

Requires Go, Docker, and the
[golang-migrate CLI](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate):

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

Start Postgres and Kafka, apply the schema, then run the API, the outbox
relay and the two workers (each in its own terminal):

```bash
docker compose up -d
migrate -path migrations -database "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable" up
go run ./cmd/api
go run ./cmd/outbox-relay
go run ./cmd/analytics-worker
go run ./cmd/notification-worker
```

Wait for `docker compose ps` to show Kafka as `(healthy)` before starting the
relay and the workers. The API works without Kafka, the relay or the
workers: events wait in the outbox until they can be published, and weekly
summaries and notifications catch up when the workers return. For the API alone, `docker compose up -d
postgres` is enough.

Events a worker couldn't process are kept in a dead-letter topic per worker.
To see them, and to send them back once the cause is fixed:

```bash
go run ./cmd/dlq list -consumer analytics
go run ./cmd/dlq replay -consumer analytics
```

Replays are safe even after later changes: analytics ignores an event
older than the last change it applied to that day, or one for a habit that
has since been deleted.

Tests: `go test ./...` needs nothing running. The analytics and
notifications database tests are skipped unless `DAILYSYNC_TEST_DATABASE_URL` points at a migrated
Postgres (the dev database is fine; they use random IDs and clean up).

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

Postgres is published on host port **5433** (not the default 5432) so it
can run alongside other local Postgres instances.

Config comes from environment variables (`DATABASE_URL`, `PORT`,
`KAFKA_BROKERS`, `LOG_FORMAT`, and `METRICS_ADDR` per process) — see
[.env.example](.env.example); the defaults already match the Compose
Postgres service, so no `.env` file is required for local dev.

## API

Authenticated endpoints take `Authorization: Bearer <token>`. Errors are
always `{"error": "<message>"}`.

| Method | Path | Auth | Responses |
|---|---|---|---|
| `GET` | `/healthz` | — | `200` ok · `503` database unreachable |
| `POST` | `/auth/register` | — | `201` user · `400` invalid input · `409` email taken |
| `POST` | `/auth/login` | — | `200` `{token, expires_at}` · `401` invalid email or password |
| `POST` | `/auth/logout` | Bearer | `204` session revoked · `401` |
| `GET` | `/me` | Bearer | `200` current user · `401` |

Passwords must be 8–128 characters. Emails are stored lowercase, so
`Bob@Example.com` and `bob@example.com` are the same account. Sessions last
30 days, and logout revokes the token immediately.

```bash
curl -X POST http://localhost:8080/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"bob@example.com","password":"correct horse battery"}'

TOKEN=$(curl -s -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"bob@example.com","password":"correct horse battery"}' | jq -r .token)

curl http://localhost:8080/me -H "Authorization: Bearer $TOKEN"
curl -X POST http://localhost:8080/auth/logout -H "Authorization: Bearer $TOKEN"
```

On Windows PowerShell, `curl` is an alias for `Invoke-WebRequest`; use
`Invoke-RestMethod` instead:

```powershell
$body = @{ email = "bob@example.com"; password = "correct horse battery" } | ConvertTo-Json
$login = Invoke-RestMethod -Method Post -Uri http://localhost:8080/auth/login -ContentType application/json -Body $body
Invoke-RestMethod -Uri http://localhost:8080/me -Headers @{ Authorization = "Bearer $($login.token)" }
```

### Tracking: categories → habits → entries

Everything below requires a Bearer token and only ever sees the caller's
own data. Another user's IDs return `404`, the same as IDs that don't exist.

| Method | Path | Body / query | Responses |
|---|---|---|---|
| `POST` | `/categories` | `{name}` | `201` · `400` · `409` name taken |
| `GET` | `/categories` | — | `200` `{categories: [...]}` |
| `PATCH` | `/categories/{id}` | `{name}` | `200` · `404` · `409` |
| `DELETE` | `/categories/{id}` | — | `204` · `404` · `409` category still has habits |
| `POST` | `/habits` | `{category_id, name, metric_kind, unit?}` | `201` · `400` · `409` |
| `GET` | `/habits` | `?category_id=` (optional) | `200` `{habits: [...]}` |
| `GET` | `/habits/{id}` | — | `200` · `404` |
| `PATCH` | `/habits/{id}` | any of `{name, category_id, unit}` | `200` · `400` · `404` |
| `DELETE` | `/habits/{id}` | — | `204` (deletes its entries) · `404` |
| `PUT` | `/habits/{id}/entries/{YYYY-MM-DD}` | `{value, note?}` | `201` created · `200` replaced · `400` · `404` |
| `GET` | `/habits/{id}/entries` | `?from=YYYY-MM-DD&to=YYYY-MM-DD` (≤ 366 days) | `200` `{entries: [...]}` |
| `DELETE` | `/habits/{id}/entries/{YYYY-MM-DD}` | — | `204` · `404` |
| `GET` | `/entries` | `?date=YYYY-MM-DD` | `200` that day's entries across all habits |

Each habit has a **metric kind** that defines what an entry's `value` means:

| `metric_kind` | `value` | `unit` |
|---|---|---|
| `boolean` | `1` done / `0` not done | not allowed |
| `count` | whole number, 0–100000 | optional, e.g. `glasses` |
| `duration` | whole minutes, 0–1440 | not allowed (always minutes) |
| `quantity` | > 0, up to 1000000, max 2 decimals | required, e.g. `L`, `km` |
| `rating` | whole number, 1–10 | not allowed |

- **One entry per habit per day.** `PUT` to the same date replaces the value,
  so retrying a request can never create a duplicate.
- **Dates are the user's own calendar day**, sent by the client as
  `YYYY-MM-DD`; the server does no timezone conversion. Dates more than one
  day ahead of the server's UTC date are rejected.
- `metric_kind` can't be changed after creation. In `PATCH /habits/{id}`,
  `"unit": null` removes the unit; leaving `unit` out keeps it.
- Values are exact decimals end to end (`numeric` in Postgres, never floats).

```bash
curl -X POST http://localhost:8080/categories -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"name":"Fitness"}'
# {"id":"<category-id>","name":"Fitness",...}

curl -X POST http://localhost:8080/habits -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"category_id":"<category-id>","name":"Water","metric_kind":"quantity","unit":"L"}'

curl -X PUT http://localhost:8080/habits/<habit-id>/entries/2026-12-18 \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"value":2.5,"note":"after gym"}'

curl "http://localhost:8080/entries?date=2026-12-18" -H "Authorization: Bearer $TOKEN"
```

### Goals and streaks

A habit can have one daily goal. The streak is the number of consecutive
days, up to today, that met it.

| Method | Path | Body / query | Responses |
|---|---|---|---|
| `PUT` | `/habits/{id}/goal` | `{comparison, target}` | `201` created · `200` replaced · `400` · `404` |
| `GET` | `/habits/{id}/goal` | — | `200` · `404` no goal, or not your habit |
| `DELETE` | `/habits/{id}/goal` | — | `204` · `404` |
| `GET` | `/habits/{id}/streak` | `?today=YYYY-MM-DD` (required) | `200` `{current_streak, done_today, goal}` · `400` · `404` |

- **`comparison`** is `at_least` (e.g. ≥ 8 glasses) or `at_most` (e.g. ≤ 120
  minutes of screen time). **`target`** follows the habit's
  `metric_kind` rules above, so a `count` goal must be a whole number.
- **What counts as a done day:** with a goal, the day's value meets it.
  Without one, any value above 0 counts. A day with no entry never counts,
  even for `at_most`.
- **Today is still in progress.** If today isn't done yet, the streak counts
  up to yesterday and `done_today` is `false`; it doesn't reset to 0.
- **`today` is the user's local date**, like entry dates. It must be within
  one day of the server's UTC date.
- Streaks are computed from entries on every request and never stored, so
  editing or deleting a past entry is reflected immediately. Deleting a habit
  deletes its goal.

```bash
curl -X PUT http://localhost:8080/habits/<habit-id>/goal \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"comparison":"at_least","target":8}'

curl "http://localhost:8080/habits/<habit-id>/streak?today=2026-12-27" \
  -H "Authorization: Bearer $TOKEN"
# {"habit_id":"<habit-id>","today":"2026-12-27","current_streak":4,"done_today":true,
#  "goal":{"comparison":"at_least","target":8}}
```

### Weekly summaries

Built by the analytics worker from events, so they lag a write by about a
second.

| Method | Path | Query | Responses |
|---|---|---|---|
| `GET` | `/habits/{id}/weekly` | `?from=YYYY-MM-DD&to=YYYY-MM-DD` (both required) | `200` `{from, to, weeks}` · `400` · `404` |

- **Weeks run Monday to Sunday.** `from` and `to` move back to their week's
  Monday, and the response's `to` is the last week's Sunday. At most 53 weeks.
- **Every week in the range is listed**, with `days_logged: 0`, `total: 0`
  and `average: null` when nothing was logged.
- `average` is `total / days_logged`, rounded to 2 decimals.
- Entries logged before events existed (Milestone 6) aren't counted.

```bash
curl "http://localhost:8080/habits/<habit-id>/weekly?from=2026-12-14&to=2026-12-27" \
  -H "Authorization: Bearer $TOKEN"
# {"habit_id":"<habit-id>","from":"2026-12-14","to":"2026-12-27","weeks":[
#  {"week_start":"2026-12-14","days_logged":3,"total":32,"average":10.67},
#  {"week_start":"2026-12-21","days_logged":0,"total":0,"average":null}]}
```

### Monthly summaries

Also built by the analytics worker, so they lag a write by about a second.

| Method | Path | Query | Responses |
|---|---|---|---|
| `GET` | `/habits/{id}/monthly` | `?from=YYYY-MM&to=YYYY-MM` (both required) | `200` `{from, to, months}` · `400` · `404` |

- **`days_met`** counts the days that meet the habit's **current** goal,
  with the same rule as streaks: at least / at most the target, or a value
  above 0 when there's no goal. Unlogged days never count. Changing or
  removing the goal recounts every month.
- **Counts, not percentages.** Each month has `days_in_month`,
  `days_logged` and `days_met`. A rate for the current month depends on
  what "today" is, which the client knows best.
- **Every month in the range is listed**, empty ones with zeros and
  `average: null`. At most 24 months.

```bash
curl "http://localhost:8080/habits/<habit-id>/monthly?from=2026-11&to=2026-12" \
  -H "Authorization: Bearer $TOKEN"
# {"habit_id":"<habit-id>","from":"2026-11","to":"2026-12","months":[
#  {"month":"2026-11","days_in_month":30,"days_logged":2,"days_met":1,"total":8,"average":4},
#  {"month":"2026-12","days_in_month":31,"days_logged":2,"days_met":0,"total":4,"average":2}]}
```

### Notifications

When an entry brings a habit's streak to **3, 7, 30 or 100 days**, the
notification worker records an in-app notification.

| Method | Path | Query | Responses |
|---|---|---|---|
| `GET` | `/notifications` | `?unread=true` (optional) | `200` `{notifications}`, newest first, up to 100 · `400` |
| `POST` | `/notifications/{id}/read` | — | `204` (repeatable) · `404` not yours |

- **Once per unbroken run.** Replacing or backfilling entries doesn't repeat
  an award; a streak that breaks and starts over earns it again. A backfill
  that jumps past several milestones awards only the highest.
- **Counted as of the day the entry was logged**, with backfilled entries
  included, just like `GET /habits/{id}/streak`.
- **A notification is a record.** Deleting an entry later doesn't remove it;
  deleting the habit does. It keeps the habit's name as it was when earned.
- In-app only: no email or push.

```bash
curl http://localhost:8080/notifications?unread=true -H "Authorization: Bearer $TOKEN"
# {"notifications":[{"id":"<id>","kind":"streak_milestone","habit_id":"<habit-id>",
#  "habit_name":"Pushups","streak_days":3,"achieved_on":"2026-12-28",
#  "message":"3-day streak on Pushups","read":false,"read_at":null,"created_at":"..."}]}

curl -X POST http://localhost:8080/notifications/<id>/read -H "Authorization: Bearer $TOKEN"
```

### Dashboard

The home screen in one call: every habit with today's value, its goal and
streak, this week and this month, plus the unread notification count.

| Method | Path | Query | Responses |
|---|---|---|---|
| `GET` | `/dashboard` | `?today=YYYY-MM-DD` (required) | `200` `{today, unread_notifications, habits}` · `400` |

- **Every habit, sorted by name** like `GET /habits`. No paging.
- **`today` follows the streak rule:** the user's local date, within one day
  of the server's UTC date.
- **Two kinds of numbers.** `today`, `goal` and `streak` are read live, so
  they reflect a write immediately. `week` and `month` come from the
  analytics worker, like `/weekly` and `/monthly`, so they can lag a write
  by about a second.
- **`days_so_far`** is today's day of the month: `days_met / days_so_far`
  is the rate so far this month.
- **A fixed number of database queries** (7), however many habits. A streak
  longer than 60 days costs one more query for that habit.

```bash
curl "http://localhost:8080/dashboard?today=2026-12-30" -H "Authorization: Bearer $TOKEN"
# {"today":"2026-12-30","unread_notifications":1,"habits":[
#  {"id":"<habit-id>","name":"Pushups","category":{"id":"<category-id>","name":"Fitness"},
#   "metric_kind":"count","unit":"reps","today":{"value":6,"done":true},
#   "goal":{"comparison":"at_least","target":5},"streak":{"current":4},
#   "week":{"week_start":"2026-12-28","days_logged":3,"total":18,"average":6},
#   "month":{"month":"2026-12","days_in_month":31,"days_so_far":30,"days_logged":4,
#            "days_met":4,"total":23,"average":5.75}}]}
```

## Events

Saving, replacing or deleting an entry, deleting a habit, and setting or
removing a goal publish events to the Kafka topic **`dailysync.entries`**
(3 partitions):

| Event | When | `data` fields |
|---|---|---|
| `EntryLogged` | an entry is saved (new or replaced) | `user_id`, `habit_id`, `entry_id`, `metric_kind`, `date`, `value`, `created` |
| `EntryDeleted` | an entry is deleted | `user_id`, `habit_id`, `entry_id`, `date` |
| `HabitDeleted` | a habit is deleted (its entries go with it) | `user_id`, `habit_id` |
| `GoalSet` | a goal is set or changed | `user_id`, `habit_id`, `comparison`, `target` |
| `GoalCleared` | a goal is removed | `user_id`, `habit_id` |

- **Written atomically with the data.** The event row is inserted into an
  `outbox` table in the same transaction as the change, so an event exists
  if and only if the change was saved. `cmd/outbox-relay` publishes waiting
  events and marks them sent.
- **Ordered per user.** The message key is the user ID, so one user's events
  always arrive in order.
- **Sequenced.** `sequence` is the event's outbox row ID. Writes to the same
  entry, or the same goal, get increasing sequences in commit order, so analytics keeps the
  last sequence it applied to each day and ignores anything older, such as
  a dead letter replayed after the entry changed or was deleted. Deleted
  habits leave a tombstone, so late events for them are ignored too.
  Events from before sequences existed count as the oldest.
- **At-least-once.** An event can occasionally be delivered twice (e.g.
  after a relay crash), so consumers skip any `event_id` they've already
  processed. Each worker records processed IDs in the same transaction as
  its update, and re-reading the whole topic changes nothing.
- **Two independent consumers.** The analytics and notification workers are
  separate consumer groups: each reads every event, at its own pace.
- **Failures are kept, not dropped.** An event with bad data goes straight
  to that worker's dead-letter topic (`dailysync.analytics.dlq`,
  `dailysync.notifications.dlq`). Any other error is retried with
  exponential backoff (1s, 2s, 4s, 8s), then dead-lettered after 5 attempts.
  While the database is unreachable, the worker waits without counting
  attempts, so an outage never fills the dead-letter topic. Each dead letter
  keeps the original message, plus headers saying where it came from and
  why it failed. `cmd/dlq replay` sends dead letters back to
  `dailysync.entries`.
- **No free text.** Entry notes are never included.

Message value:

```json
{
  "event_id": "f88c11ee-7c7d-4d02-8e31-abf949e74d53",
  "event_type": "EntryLogged",
  "sequence": 24,
  "occurred_at": "2026-12-27T19:33:29.047883Z",
  "data": {
    "user_id": "<user-id>", "habit_id": "<habit-id>", "entry_id": "<entry-id>",
    "metric_kind": "count", "date": "2026-12-27", "value": 20, "created": true
  }
}
```

`event_id` and `event_type` are also sent as Kafka headers. To watch events
locally:

```bash
docker compose exec kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic dailysync.entries --from-beginning
```

## Observability

Every process logs structured lines with `log/slog` and serves Prometheus
metrics on its own port. Prometheus and Grafana run in Docker Compose under
the `observability` profile:

```bash
docker compose --profile observability up -d
```

- **Grafana:** http://localhost:3000 opens on the provisioned **DailySync**
  dashboard (no login; local use only).
- **Prometheus:** http://localhost:9090 (`/targets` shows what it scrapes).
- **Raw metrics:** API `:9100`, outbox relay `:9101`, analytics worker
  `:9102`, notification worker `:9103`, each at `/metrics`.

| Metric | What it tells you |
|---|---|
| `up` | whether Prometheus can reach each process |
| `dailysync_http_requests_total{route,status}`, `dailysync_http_request_duration_seconds{route}` | API traffic, errors and latency, by route pattern (`GET /habits/{id}/streak`) |
| `dailysync_outbox_unpublished_events`, `dailysync_outbox_oldest_unpublished_age_seconds` | events waiting for the relay; reported by the API so it's visible while the relay is down |
| `dailysync_outbox_published_total`, `dailysync_outbox_publish_errors_total` | what the relay published, and failed batches |
| `dailysync_events_handled_total{consumer,event_type,outcome}` | what each worker did with each event: `applied`, `duplicate`, `stale`, `milestone_created`, ... |
| `dailysync_event_age_seconds{consumer}` | seconds from the database write to the projection: how far `/weekly`, `/monthly` and `/dashboard` lag |
| `dailysync_consumer_retries_total`, `..._outage_waits_total`, `..._dead_letters_total{reason}` | the retry and dead-letter handling at work |
| `dailysync_db_pool_*` | database connections in use, idle, and waits |

**Request IDs:** every response has an `X-Request-ID` header. Send your own
(1–64 characters of letters, digits, `.`, `_`, `-`) and it's kept;
otherwise one is generated. The same ID is on every log line for that
request, so an error can be found from the header alone.

Logs are `key=value` text by default; set `LOG_FORMAT=json` for one JSON
object per line.

## Project structure

```
cmd/api/              # entry point — thin wiring only
cmd/outbox-relay/     # publishes outbox events to Kafka (separate process)
cmd/analytics-worker/ # consumes events into weekly summaries (separate process)
cmd/notification-worker/ # consumes events into streak notifications (separate process)
cmd/dlq/              # lists and replays dead-lettered events (command-line tool)
internal/
  auth/                # accounts, sessions, RequireAuth middleware
  lifestyle/           # categories, habits, daily entries
  goals/               # daily goals, streaks computed on read
  analytics/           # event projector (worker) + weekly summary API
  notifications/       # streak-milestone projector (worker) + notifications API
  dashboard/           # home screen: combines the modules above, owns no tables
  platform/
    db/                # Postgres connection pool
    httpjson/          # shared JSON request/response helpers
    httpserver/        # route table, health check, request IDs + HTTP metrics
    outbox/            # transactional outbox: enqueue + relay loop
    kafka/             # Kafka client, topic setup, publisher, consumer loop, dead letters
    failure/           # marks errors that retrying can't fix
    logging/           # slog setup, request IDs on log lines
    metrics/           # Prometheus registry, /metrics server, pool + event metrics
migrations/            # SQL schema migrations (golang-migrate)
observability/         # Prometheus config, Grafana data source + dashboard
docs/
  adr/                 # Architecture Decision Records
  diagrams/            # versioned Mermaid architecture diagrams
```

## Documentation

- [Architecture Decision Records](docs/adr/) — what was chosen, what was
  rejected, and why
- [Architecture diagrams](docs/diagrams/architecture.md) — current and
  target system shape
