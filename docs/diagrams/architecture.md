# Architecture

## Current — Modular Monolith (v1)

One Go service, one Postgres database. Internal packages are separated by
domain (`auth`, `lifestyle`, `goals`) so they can be extracted into
independent services later without a rewrite — no service split happens
without a concrete driver (independent scaling, an async workflow, or a
fault-isolation need).

```mermaid
flowchart TB
    Client["Client app<br/>(web/mobile)"]

    subgraph API["Go API service (single binary)"]
        Router["httpserver<br/>route table, health check"]
        AuthPkg["internal/auth<br/>register, login, logout, sessions,<br/>RequireAuth middleware"]
        LifestylePkg["internal/lifestyle<br/>categories, habits, daily entries"]
        GoalsPkg["internal/goals<br/>daily goals, streaks (computed on read)"]
        AnalyticsPkg["internal/analytics<br/>weekly summaries (read side)"]
        NotificationsPkg["internal/notifications<br/>streak notifications (read side)"]
        DashboardPkg["internal/dashboard<br/>home screen, owns no tables"]
        JSONPkg["internal/platform/httpjson<br/>JSON request/response helpers"]
        DBPkg["internal/platform/db<br/>connection pool"]
    end

    PG[("PostgreSQL<br/>domain tables + outbox<br/>+ analytics and notifications tables")]
    Relay["cmd/outbox-relay<br/>(separate process)"]
    Kafka[["Kafka<br/>dailysync.entries"]]
    Worker["cmd/analytics-worker<br/>(separate process)"]
    NotifyWorker["cmd/notification-worker<br/>(separate process)"]
    DLQs[["Dead-letter topics<br/>one per consumer"]]
    DLQTool["cmd/dlq<br/>list, replay"]

    Client -->|REST/JSON + Bearer token| Router
    Router --> AuthPkg
    Router --> LifestylePkg
    Router --> GoalsPkg
    Router --> AnalyticsPkg
    Router --> NotificationsPkg
    Router --> DashboardPkg
    DashboardPkg -->|batched reads<br/>via Go interfaces| LifestylePkg
    DashboardPkg --> GoalsPkg
    DashboardPkg --> AnalyticsPkg
    DashboardPkg --> NotificationsPkg
    AuthPkg --> JSONPkg
    AuthPkg --> DBPkg
    LifestylePkg -.userID from request context.-> AuthPkg
    GoalsPkg -.userID from request context.-> AuthPkg
    GoalsPkg -->|habits + recent entries<br/>via a Go interface| LifestylePkg
    GoalsPkg --> JSONPkg
    LifestylePkg --> DBPkg
    GoalsPkg -->|goal + outbox row,<br/>one transaction| DBPkg
    AnalyticsPkg -->|habit ownership<br/>via a Go interface| LifestylePkg
    AnalyticsPkg --> DBPkg
    NotificationsPkg --> DBPkg
    DBPkg --> PG
    Relay -->|poll unpublished,<br/>mark sent| PG
    Relay -->|entry events,<br/>key = user_id| Kafka
    Kafka -->|consumer group| Worker
    Worker -->|dedupe + update summaries,<br/>one transaction per event| PG
    Kafka -->|second consumer group| NotifyWorker
    NotifyWorker -->|streaks via goals' code| GoalsPkg
    NotifyWorker -->|dedupe + award milestones| PG
    Worker -.events that can't be processed.-> DLQs
    NotifyWorker -.events that can't be processed.-> DLQs
    DLQTool -->|read| DLQs
    DLQTool -->|replay| Kafka
```

Protected routes are wrapped in `auth.RequireAuth`, which resolves the Bearer
token to a session and puts the user ID in the request context. Domain
packages read it from there and pass it into every query, so a request can
only ever touch its own user's data.

`goals` never queries lifestyle's tables. It reads habits and entries by
calling `lifestyle` through a small interface, so each package owns its own
tables. The dependency only points one way (`goals → lifestyle`).

**Events (Milestone 6):** saving an entry also writes an `EntryLogged` row
to an `outbox` table **in the same transaction**, so the event exists if
and only if the entry was saved. A separate process, `cmd/outbox-relay`,
publishes outbox rows to Kafka (keyed by user, so each user's events stay in
order) and marks them sent. The API never talks to Kafka, so a broker outage
delays events but never fails a request. Delivery is at-least-once; every
event has an `event_id` for consumers to deduplicate on.

**Analytics (Milestone 7a):** deletes now emit events too (`EntryDeleted`,
`HabitDeleted`). `cmd/analytics-worker` consumes the topic and, for each
event in one transaction, records its `event_id` (skipping duplicates),
updates the day's value and rebuilds that week's summary. The API serves
those summaries at `GET /habits/{id}/weekly`. The analytics tables have no
foreign keys into lifestyle's; deletes reach them as events, as they would
if analytics had its own database. The numbers are eventually consistent:
they lag a write by about a second, and catch up if the worker was down.

**Notifications (Milestone 7b):** `cmd/notification-worker` is a second,
independent consumer group on the same topic. When an entry brings a habit's
streak (as of the event's day) to 3, 7, 30 or 100 days, it records an in-app
notification, once per unbroken run. It gets streaks by calling goals' code
in-process, never goals' tables. The API lists them at `GET /notifications`
and marks them read at `POST /notifications/{id}/read`.

**Failures (Milestone 8a):** a worker never drops an event and never retries
one forever.
- **Bad data** goes straight to that worker's dead-letter topic.
- **Any other error** is retried with exponential backoff, and dead-lettered
  after 5 attempts, but only while the database is reachable. During an
  outage the worker waits and counts nothing.

`cmd/dlq` lists dead letters and replays them back into `dailysync.entries`
after a fix. The other worker skips a replayed event it has already handled.

**Ordered replays (Milestone 8b):** every event carries a `sequence`, its
outbox row ID. Analytics remembers the last sequence it applied to each
habit and day, even after the day is deleted, and keeps a tombstone for each
deleted habit. A replayed event older than either is recorded as processed
and ignored, so a late replay can't bring back a deleted day or an old
value.

**Monthly summaries (Milestone 9a):** goals now publish `GoalSet` and
`GoalCleared` through the outbox, like entries. The analytics worker keeps
its own copy of each habit's goal and a monthly summary per habit: days
logged, total, and days that met the goal. A goal change recounts every
month for that habit. Each event recounts from what analytics has stored,
so goal events and entry events can arrive in either order and still give
the same numbers. The API serves them at `GET /habits/{id}/monthly`.

**Dashboard (Milestone 9b):** `GET /dashboard` returns the home screen in
one call: every habit with today's value, its goal, streak, this week and
this month, plus the unread notification count. `internal/dashboard` owns no
tables; it calls one batched method on each module, so a page costs the
same 7 queries for 3 habits or 20. Streaks are still computed on read, from
one query for the last 60 entries of every habit. The week and month come
from the analytics worker, so they can lag a write by about a second.

## Observability (Milestone 10a)

```mermaid
flowchart LR
    subgraph Procs["Go processes"]
        API["API<br/>/metrics :9100"]
        Relay["Outbox relay<br/>/metrics :9101"]
        AW["Analytics worker<br/>/metrics :9102"]
        NW["Notification worker<br/>/metrics :9103"]
    end

    Prom[("Prometheus<br/>scrapes every 5s")]
    Graf["Grafana<br/>DailySync dashboard"]
    PG[("PostgreSQL<br/>outbox")]

    Prom --> API & Relay & AW & NW
    Graf -->|PromQL| Prom
    API -.->|outbox backlog,<br/>read on scrape| PG
```

Each process logs structured lines with `log/slog` and serves Prometheus
metrics on its own port. The API adds a request ID to every request (echoed
in `X-Request-ID`) and counts requests by route pattern. The workers report
events handled by outcome, retries, dead letters, and **event age**: the
seconds from the database write to the projection, which is how far
`/weekly`, `/monthly` and the dashboard lag. The API also reports the
outbox backlog, so it stays visible while the relay is down. Prometheus and
Grafana run in Docker Compose under the `observability` profile.

## Target — Event-Driven

The outbox and relay have existed since Milestone 6, both workers since
Milestone 7, dead-letter topics and ordered replays since Milestone 8, and
goal events since Milestone 9a, the dashboard since Milestone 9b, and
metrics, structured logs and a Grafana dashboard since Milestone 10a. Next
are benchmarks and failure drills (10b), then containers and CI (10c).
The outbox
guarantees an event is published if and only if its database transaction
actually committed, avoiding the dual-write problem of publishing directly
from the request path.

```mermaid
flowchart TB
    Client["Client app"]

    subgraph API["Go API service"]
        Router["httpserver"]
        AuthPkg["internal/auth"]
        LifestylePkg["internal/lifestyle"]
        GoalsPkg["internal/goals"]
        Outbox["outbox writer<br/>(same DB txn as the domain write)"]
    end

    PG[("PostgreSQL<br/>domain tables + outbox table")]
    Publisher["Outbox publisher"]
    Kafka[["Kafka<br/>EntryLogged, EntryDeleted, ..."]]

    AnalyticsWorker["Analytics worker<br/>weekly summaries"]
    NotificationWorker["Notification worker<br/>streak milestones, reminders later"]
    DLQ[["Dead-letter topic per consumer"]]

    Client -->|REST/JSON| Router
    Router --> AuthPkg & LifestylePkg & GoalsPkg
    LifestylePkg -->|same txn| Outbox
    GoalsPkg -->|same txn| Outbox
    Outbox --> PG
    Publisher -->|poll unpublished rows| PG
    Publisher -->|publish, then mark sent| Kafka
    Kafka --> AnalyticsWorker
    Kafka --> NotificationWorker
    AnalyticsWorker -.retry exhausted.-> DLQ
    NotificationWorker -.retry exhausted.-> DLQ
    AnalyticsWorker --> PG
```

Consumers are idempotent, so Kafka's at-least-once delivery can't
double-count a streak or resend a notification. See
[ADRs](../adr/) for the reasoning once these decisions are finalized.
