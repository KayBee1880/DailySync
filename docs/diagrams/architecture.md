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
        Router["httpserver<br/>routing, middleware"]
        AuthPkg["internal/auth<br/>register, login, sessions"]
        LifestylePkg["internal/lifestyle<br/>categories, habits, entries, streaks"]
        GoalsPkg["internal/goals<br/>goal CRUD, progress calc"]
        DBPkg["internal/platform/db<br/>connection pool"]
    end

    PG[("PostgreSQL")]

    Client -->|REST/JSON| Router
    Router --> AuthPkg
    Router --> LifestylePkg
    Router --> GoalsPkg
    AuthPkg --> DBPkg
    LifestylePkg --> DBPkg
    GoalsPkg --> DBPkg
    DBPkg --> PG
```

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
