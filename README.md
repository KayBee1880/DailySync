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
| Migrations | [golang-migrate](https://github.com/golang-migrate/migrate) | Plain paired up/down SQL files, applied explicitly rather than on app startup |
| Auth | Argon2id + opaque session tokens | Memory-hard password hashing; DB-backed sessions (stored hashed) so logout revokes immediately, with no signing keys to manage |
| Local dev | Docker Compose | One-command Postgres for local development |
| *Planned* | Kafka, Prometheus, Grafana | Async event processing and observability — introduced in later milestones, not up front |

## Roadmap

- [x] **1. Product & domain modeling**
- [x] **2. Repo scaffold + service boundaries**
- [x] **3. Auth + user isolation**
- [ ] 4. Core entry workflow (categories → habits → entries) *(next)*
- [ ] 5. Goals + streak calculation
- [ ] 6. Kafka + transactional outbox
- [ ] 7. Analytics + notification consumers
- [ ] 8. Retry handling, idempotency, dead-letter queues
- [ ] 9. Dashboards + derived summaries
- [ ] 10. Observability, benchmarking, failure testing, deployment automation

## Getting started

Requires Go, Docker, and the
[golang-migrate CLI](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate):

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

Start Postgres, apply the schema, run the API:

```bash
docker compose up -d postgres
migrate -path migrations -database "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable" up
go run ./cmd/api
```

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

Postgres is published on host port **5433** (not the default 5432) so it
can run alongside other local Postgres instances.

Config comes from environment variables (`DATABASE_URL`, `PORT`) — see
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

## Project structure

```
cmd/api/              # entry point — thin wiring only
internal/
  auth/                # accounts, sessions, RequireAuth middleware
  lifestyle/           # categories, habits, entries, streaks (Milestone 4)
  goals/               # goal tracking, progress (Milestone 5)
  platform/
    db/                # Postgres connection pool
    httpjson/          # shared JSON request/response helpers
    httpserver/        # route table, health check
migrations/            # SQL schema migrations (golang-migrate)
docs/
  adr/                 # Architecture Decision Records
  diagrams/            # versioned Mermaid architecture diagrams
```

## Documentation

- [Architecture Decision Records](docs/adr/) — what was chosen, what was
  rejected, and why
- [Architecture diagrams](docs/diagrams/architecture.md) — current and
  target system shape
