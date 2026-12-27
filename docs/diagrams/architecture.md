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
        JSONPkg["internal/platform/httpjson<br/>JSON request/response helpers"]
        DBPkg["internal/platform/db<br/>connection pool"]
    end

    PG[("PostgreSQL")]

    Client -->|REST/JSON + Bearer token| Router
    Router --> AuthPkg
    Router --> LifestylePkg
    Router --> GoalsPkg
    AuthPkg --> JSONPkg
    AuthPkg --> DBPkg
    LifestylePkg -.userID from request context.-> AuthPkg
    GoalsPkg -.userID from request context.-> AuthPkg
    GoalsPkg -->|habits + recent entries<br/>via a Go interface| LifestylePkg
    GoalsPkg --> JSONPkg
    LifestylePkg --> DBPkg
    GoalsPkg --> DBPkg
    DBPkg --> PG
```

Protected routes are wrapped in `auth.RequireAuth`, which resolves the Bearer
token to a session and puts the user ID in the request context. Domain
packages read it from there and pass it into every query, so a request can
only ever touch its own user's data.

`goals` never queries lifestyle's tables. It reads habits and entries by
calling `lifestyle` through a small interface, so each package owns its own
tables. The dependency only points one way (`goals → lifestyle`).

## Target — Event-Driven (Milestone 6+)

Writes emit domain events via a transactional outbox once the analytics and
notification workers exist to consume them — the outbox guarantees an event
is published if and only if its database transaction actually committed,
avoiding the dual-write problem of publishing directly from the request
path.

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
    Kafka[["Kafka<br/>HabitCompleted, EntryCreated, ..."]]

    AnalyticsWorker["Analytics worker<br/>daily/weekly summaries, streaks"]
    NotificationWorker["Notification worker<br/>reminders, milestones"]
    DLQ[["Dead-letter topic"]]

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
