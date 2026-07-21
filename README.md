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
  [transactional outbox pattern](docs/adr/) arrive in the milestone where a
  real consumer (the analytics worker) needs them — not before, and not as
  a resume-driven default.
- **Decisions are recorded, not just made.** Every non-trivial technical
  choice — and what was rejected instead, and why — is logged as it happens.
  See [Architecture Decision Records](docs/adr/).
- **No manufactured metrics.** Performance claims only ship with a
  repeatable benchmark attached, once there's something real to measure.

## Architecture

Single Go service (`cmd/api`) with internal packages split by domain,
sharing one Postgres database today; Kafka-based async processing arrives
once there's a consumer that needs it.

```mermaid
flowchart LR
    Client["Client app"] -->|REST/JSON| API["Go API service<br/>(auth · lifestyle · goals)"]
    API --> PG[("PostgreSQL")]
```

Full current-state and target-state diagrams: [docs/diagrams/architecture.md](docs/diagrams/architecture.md).

## Tech stack

| Layer | Choice | Why |
|---|---|---|
| Language | Go | Explicit error handling and goroutines fit the concurrent worker/consumer code later milestones need |
| Database | PostgreSQL (via [pgx](https://github.com/jackc/pgx)) | Strong consistency for user-owned records; native driver over `database/sql` since there's no plan to swap databases |
| Local dev | Docker Compose | One-command Postgres for local development |
| *Planned* | Kafka, Prometheus, Grafana | Async event processing and observability — introduced in later milestones, not up front |

## Roadmap

- [x] **1. Product & domain modeling**
- [x] **2. Repo scaffold + service boundaries** *(current)*
- [ ] 3. Auth + user isolation
- [ ] 4. Core entry workflow (categories → habits → entries)
- [ ] 5. Goals + streak calculation
- [ ] 6. Kafka + transactional outbox
- [ ] 7. Analytics + notification consumers
- [ ] 8. Retry handling, idempotency, dead-letter queues
- [ ] 9. Dashboards + derived summaries
- [ ] 10. Observability, benchmarking, failure testing, deployment automation

## Getting started

Requires Go and Docker.

```bash
docker compose up -d postgres
go run ./cmd/api
```

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

Config comes from environment variables (`DATABASE_URL`, `PORT`) — see
[.env.example](.env.example); the defaults already match the Compose
Postgres service, so no `.env` file is required for local dev.

## Project structure

```
cmd/api/              # entry point — thin wiring only
internal/
  auth/                # accounts, sessions (Milestone 3)
  lifestyle/           # categories, habits, entries, streaks (Milestone 4)
  goals/               # goal tracking, progress (Milestone 5)
  platform/
    db/                # Postgres connection pool
    httpserver/         # router, health check
migrations/            # SQL schema migrations
docs/
  adr/                 # Architecture Decision Records
  diagrams/            # versioned Mermaid architecture diagrams
```

## Documentation

- [Architecture Decision Records](docs/adr/) — what was chosen, what was
  rejected, and why
- [Architecture diagrams](docs/diagrams/architecture.md) — current and
  target system shape
