# Event Ingestion & Processing Service

A service for ingesting and processing user activity events (login, purchase, page_view, download, subscription, etc.).

## Table of Contents

- [Tech Stack](#tech-stack)
- [Project Structure](#project-structure)
- [Requirements](#requirements)
- [Running Locally](#running-locally)
  - [Using Docker Compose](#using-docker-compose-recommended)
  - [Without Docker](#without-docker-native)
- [Testing](#testing)
- [Environment Variables](#environment-variables)
- [API](#api)
  - [Create Event](#create-event)
  - [Get Event by ID](#get-event-by-id)
  - [List Events by User](#list-events-by-user)
  - [Process Event](#process-event)
  - [Get Stats](#get-stats)

## Tech Stack

- **Go 1.26** — application language
- **Gin** — HTTP framework
- **PostgreSQL 18** — event storage
- **pgx/v5** — PostgreSQL driver
- **golang-migrate** — database migrations
- **testify** — test assertions
- **Docker Compose** — local environment

## Project Structure

```
.
├── cmd/
│   └── app/
│       └── main.go                 — entrypoint, graceful shutdown
├── internal/
│   ├── app/
│   │   └── app.go                  — dependency wiring, server lifecycle
│   ├── config/
│   │   └── config.go               — environment variable loading
│   ├── db/
│   │   ├── db.go                   — pgxpool connection setup
│   │   ├── tx_manager.go           — TxManager, Querier interface, tx-in-context helpers
│   │   └── migrate.go              — migration runner (unused; runs via CLI)
│   ├── domain/
│   │   └── event.go                — Event entity and status enum
│   ├── repository/
│   │   └── postgres/
│   │       └── event_repository.go — PostgreSQL implementation
│   ├── service/
│   │   └── event_service.go        — business logic, all event state transitions
│   ├── stats/
│   │   └── stats.go                — in-memory atomic counters, Snapshot()
│   ├── worker/
│   │   └── worker_pool.go          — background job processing with retries
│   └── transport/
│       └── http/
│           ├── dto/                — request and response structs
│           ├── handlers/           — Gin route handlers
│           └── middleware.go       — logging, request ID, recovery, timeout
├── pkg/
│   └── logger/
│       └── logger.go               — slog JSON logger factory
├── docs/
│   └── swagger.yaml                — OpenAPI 3.0 documentation
├── docker/
│   └── app/
│       └── Dockerfile              — multi-stage: base/dev (local) + builder/prod (production)
├── migrations/                     — SQL migration files
├── Makefile
└── compose.yaml                    — Docker Compose (app + PostgreSQL)
```

## Requirements

- Docker and Docker Compose **or**
- Go 1.26+ and a running PostgreSQL instance

## Running Locally

### Using Docker Compose (recommended)

1. Copy `.env.example` to `.env` (or create `.env` manually):

```env
# application
APP_PORT=8080
GIN_MODE=debug
LOG_LEVEL=info
DB_URL=postgres://app:secret@db:5432/app?sslmode=disable
WORKERS_NUMBER=3
REQUEST_TIMEOUT_S=30

# docker
POSTGRES_DB=app
POSTGRES_USER=app
POSTGRES_PASSWORD=secret

EXTERNAL_APP_PORT=8080
EXTERNAL_POSTGRES_PORT=5432
```

2. Start the services:

```bash
make up
```

The application will be available at `http://localhost:8080`.

3. Verify it's running:

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

4. Stop the services:

```bash
make down
```

To also remove the database volume:

```bash
docker compose down -v
```

### Building for Production

```bash
docker build --target prod -t event-service:latest .
```

The `prod` target is a minimal Alpine image containing only the compiled binary, the migrate CLI, and the `migrations/` directory. The Go toolchain and source code are not included.

### Without Docker (native)

1. Make sure PostgreSQL is running and accessible.

2. Create a `.env` file in the project root with your connection settings, pointing to the DB host (e.g. `localhost`):

```env
APP_PORT=8080
GIN_MODE=debug
DB_URL=postgres://app:secret@localhost:5432/app?sslmode=disable
```

3. Run the application:

```bash
go run cmd/app/main.go
```

## Testing

All test commands require the Docker Compose stack to be running (`make up`).

```bash
make test              # unit + integration tests
make test-unit         # unit tests only (no DB required)
make test-integration  # integration tests against the db service
```

Unit tests cover the service, worker pool, stats, and HTTP handlers using in-memory mocks.

Integration tests (`internal/repository/postgres`) spin up a dedicated `testdb` database on the running PostgreSQL instance, apply migrations, and tear down on every run for a clean state.

## Environment Variables

| Variable                 | Description                       | Default  |
|--------------------------|-----------------------------------|----------|
| `APP_PORT`               | HTTP server port                  | `8080`   |
| `GIN_MODE`               | Gin mode (`debug` / `release`)    | `debug`  |
| `LOG_LEVEL`              | Log level (`info` / `debug`)      | `info`   |
| `DB_URL`                 | PostgreSQL connection DSN         | —        |
| `WORKERS_NUMBER`         | Background worker pool size       | `3`      |
| `REQUEST_TIMEOUT_S`      | Per-request context timeout (sec) | `30`     |
| `POSTGRES_DB`            | Database name (Docker)            | `app`    |
| `POSTGRES_USER`          | Database user (Docker)            | `app`    |
| `POSTGRES_PASSWORD`      | Database password (Docker)        | `secret` |
| `EXTERNAL_APP_PORT`      | External app port (Docker)        | `8080`   |
| `EXTERNAL_POSTGRES_PORT` | External PostgreSQL port (Docker) | `5432`   |

## API

| Method | Path                  | Description                  |
|--------|-----------------------|------------------------------|
| GET    | `/health`             | Health check                 |
| GET    | `/stats`              | Worker pool statistics       |
| POST   | `/events`             | Create event                 |
| GET    | `/events?user_id=`    | List events by user          |
| GET    | `/events/:id`         | Get event by ID              |
| POST   | `/events/:id/process` | Enqueue event for processing |

Full API documentation available in [`docs/swagger.yaml`](docs/swagger.yaml) (OpenAPI 3.0).

### Create Event

```bash
curl -X POST http://localhost:8080/events \
  -H "Content-Type: application/json" \
  -d '{"user_id": "550e8400-e29b-41d4-a716-446655440000", "type": "purchase", "payload": {"order_id": "12345", "amount": 99.99}}'
```

Response (`201 Created`):

```json
{
  "id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "purchase",
  "payload": {"order_id": "12345", "amount": 99.99},
  "status": "new",
  "created_at": "2026-02-16T12:00:00Z"
}
```

### Get Event by ID

```bash
curl http://localhost:8080/events/7c9e6679-7425-40de-944b-e07fc1f90ae7
```

### List Events by User

```bash
curl http://localhost:8080/events?user_id=550e8400-e29b-41d4-a716-446655440000
```

### Process Event

Enqueues an event for background processing. The event status changes to `processing`, and a worker picks it up asynchronously.

```bash
curl -X POST http://localhost:8080/events/7c9e6679-7425-40de-944b-e07fc1f90ae7/process
```

Response (`202 Accepted`):

```json
{
  "id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "purchase",
  "payload": {"order_id": "12345", "amount": 99.99},
  "status": "processing",
  "created_at": "2026-02-16T12:00:00Z"
}
```

### Get Stats

Returns in-memory worker pool counters accumulated since service start. No middleware is applied (same as `/health`).

```bash
curl http://localhost:8080/stats
```

Response (`200 OK`):

```json
{
  "events_enqueued": 42,
  "events_processed": 38,
  "events_failed": 3,
  "queue_full_errors": 1,
  "uptime_seconds": 3600.5,
  "collected_at": "2026-02-19T12:00:00Z"
}
```

| Field               | Description                                             |
|---------------------|---------------------------------------------------------|
| `events_enqueued`   | Events successfully placed in the worker queue          |
| `events_processed`  | Events processed and marked `done` in the DB            |
| `events_failed`     | Events that exhausted all retry attempts                |
| `queue_full_errors` | Times `Enqueue` was rejected because the queue was full |
| `uptime_seconds`    | Seconds elapsed since the service started               |
| `collected_at`      | Timestamp when the snapshot was taken                   |
