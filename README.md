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
  - [Metrics](#metrics)
  - [Prometheus Queries](#prometheus-queries)
  - [Swagger UI](#swagger-ui)

## Tech Stack

- **Go 1.26** — application language
- **Gin** — HTTP framework
- **PostgreSQL 18** — event storage
- **pgx/v5** — PostgreSQL driver
- **golang-migrate** — database migrations
- **Prometheus** — metrics scraping and storage (`/metrics` endpoint)
- **Grafana** — metrics visualization (pre-built dashboard, `http://localhost:3000`)
- **gin-swagger** — Swagger UI (`/swagger/index.html`)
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
│   ├── transport/
│   │   └── http/
│   │       ├── dto/                — request and response structs
│   │       ├── handlers/           — Gin route handlers
│   │       └── middleware.go       — logging, request ID, recovery, timeout, rate limiting
│   └── metrics/
│       └── metrics.go              — Prometheus metrics definitions and collectors
├── pkg/
│   └── logger/
│       └── logger.go               — slog JSON logger factory
├── docs/
│   ├── openapi.yaml                — OpenAPI 3.0 documentation
│   └── embed.go                    — embeds openapi.yaml into the binary
├── docker/
│   ├── app/
│   │   └── Dockerfile              — multi-stage: base/dev (local) + builder/prod (production)
│   ├── prometheus/
│   │   └── prometheus.yml          — scrape config (app:8080/metrics, 15s interval, 7d retention)
│   └── grafana/
│       ├── provisioning/           — auto-provisioned datasource (Prometheus) and dashboard provider
│       └── dashboards/
│           └── event-service.json  — pre-built dashboard: HTTP, worker pool, DB pool panels
├── migrations/                     — SQL migration files
├── Makefile
└── compose.yaml                    — Docker Compose (app + PostgreSQL)
```

## Architecture

### Component Interactions

```mermaid
flowchart TD
    Client -->|HTTP| MW["Middleware chain\nLogging, RequestID, Recovery\nTimeout, RateLimit"]
    MW --> H[Gin Handlers]
    H -->|EventService interface| S[EventService]
    S -->|EventRepository interface| R[PostgreSQL Repository]
    S -->|JobQueue interface| W[Worker Pool]
    W -->|EventFinalizer interface| S
    R -->|pgx/v5| DB[(PostgreSQL)]
    S -->|TxManager interface| TM[TxManager]
    TM -->|pgx.Tx in context| R

    subgraph Observability
        H --> PM[PrometheusMiddleware]
        W --> ST[Stats]
        DB --> DBC[DBPoolCollector]
        PM & ST & DBC --> ME[GET /metrics]
    end
```

### Event Lifecycle

```mermaid
stateDiagram-v2
    [*] --> new : POST /events (create)
    new --> processing : POST /events/id/process (enqueue)
    processing --> done : worker MarkDone
    processing --> processing : retry on error, up to 3 attempts
    processing --> failed : retries exhausted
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
RATE_LIMIT_RPS=100
RATE_LIMIT_BURST=20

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

3. Run the application:

```bash
make run
```

Compiles and starts the app in the foreground. Press Ctrl+C to stop. The application will be available at `http://localhost:8080`.

4. Verify it's running:

```bash
curl http://localhost:8080/health
# {"status":"ok","db":"ok"}
```

5. Open the Grafana dashboard:

```
http://localhost:3000
```

Login with `admin` / value of `GRAFANA_PASSWORD` (default: `admin`). The **event-service** dashboard is pre-provisioned with HTTP, worker pool, and DB pool panels. Prometheus is available at `http://localhost:9090`.

6. Stop the services:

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

| Variable                 | Description                                    | Default  |
|--------------------------|------------------------------------------------|----------|
| `APP_PORT`               | HTTP server port                               | `8080`   |
| `GIN_MODE`               | Gin mode (`debug` / `release`)                 | `debug`  |
| `LOG_LEVEL`              | Log level (`info` / `debug`)                   | `info`   |
| `DB_URL`                 | PostgreSQL connection DSN                      | —        |
| `WORKERS_NUMBER`         | Background worker pool size                    | `3`      |
| `REQUEST_TIMEOUT_S`      | Per-request context timeout (sec)              | `30`     |
| `RATE_LIMIT_RPS`         | Per-IP rate limit (requests per second)        | `100`    |
| `RATE_LIMIT_BURST`       | Per-IP token bucket burst size                 | `20`     |
| `SWAGGER_ENABLED`        | Enable Swagger UI (`true` / `false`)           | `false`  |
| `POSTGRES_DB`            | Database name (Docker)                         | `app`    |
| `POSTGRES_USER`          | Database user (Docker)                         | `app`    |
| `POSTGRES_PASSWORD`      | Database password (Docker)                     | `secret` |
| `EXTERNAL_APP_PORT`      | External app port (Docker)                     | `8080`   |
| `EXTERNAL_POSTGRES_PORT` | External PostgreSQL port (Docker)              | `5432`   |
| `GRAFANA_PASSWORD`       | Grafana admin password (Docker)                | `admin`  |

## API

| Method | Path                  | Description                                     |
|--------|-----------------------|-------------------------------------------------|
| GET    | `/health`             | Health check (pings DB; returns status + db)    |
| GET    | `/stats`              | Worker pool statistics                          |
| GET    | `/metrics`            | Prometheus metrics                              |
| GET    | `/openapi.yaml`       | Raw OpenAPI 3.0 spec (requires SWAGGER_ENABLED) |
| GET    | `/swagger/index.html` | Interactive Swagger UI (requires SWAGGER_ENABLED) |
| POST   | `/events`             | Create event                                    |
| GET    | `/events?user_id=`    | List events by user                             |
| GET    | `/events/:id`         | Get event by ID                                 |
| POST   | `/events/:id/process` | Enqueue event for processing                    |

Full API documentation available in [`docs/openapi.yaml`](docs/openapi.yaml) (OpenAPI 3.0) or via the Swagger UI at `http://localhost:8080/swagger/index.html` (requires `SWAGGER_ENABLED=true`).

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

### Metrics

Returns Prometheus metrics in text format. Tracked metrics include:

| Metric                              | Type      | Labels                    | Description                          |
|-------------------------------------|-----------|---------------------------|--------------------------------------|
| `http_request_duration_seconds`     | Histogram | `method`, `path`, `status`| HTTP request latency                 |
| `http_requests_total`               | Counter   | `method`, `path`, `status`| Total HTTP requests                  |
| `worker_events_enqueued_total`      | Counter   | —                         | Events enqueued for processing       |
| `worker_events_processed_total`     | Counter   | —                         | Events successfully processed        |
| `worker_events_failed_total`        | Counter   | —                         | Events that exhausted all retries    |
| `worker_queue_full_total`           | Counter   | —                         | Enqueue rejections (queue full)      |
| `db_pool_total_conns`               | Gauge     | —                         | Total connections in the pool        |
| `db_pool_idle_conns`                | Gauge     | —                         | Idle connections                     |
| `db_pool_acquired_conns`            | Gauge     | —                         | In-use connections                   |
| `db_pool_max_conns`                 | Gauge     | —                         | Pool maximum                         |

```bash
curl http://localhost:8080/metrics
```

### Prometheus Queries

Open `http://localhost:9090` and run queries in the expression browser.

**HTTP Traffic**

```promql
# Request rate by endpoint and status code (req/s, 1-minute window)
sum(rate(http_requests_total[1m])) by (method, path, status)

# 5xx error rate
sum(rate(http_requests_total{status=~"5.."}[1m]))

# Error ratio (fraction of requests returning 5xx)
sum(rate(http_requests_total{status=~"5.."}[1m]))
  / sum(rate(http_requests_total[1m]))
```

**HTTP Latency**

```promql
# p50 / p95 / p99 across all endpoints
histogram_quantile(0.50, sum(rate(http_request_duration_seconds_bucket[1m])) by (le))
histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[1m])) by (le))
histogram_quantile(0.99, sum(rate(http_request_duration_seconds_bucket[1m])) by (le))

# p95 broken down by endpoint
histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[1m])) by (le, path))
```

**Worker Pool**

```promql
# Events processed per second
rate(worker_events_processed_total[1m])

# Events failed per second
rate(worker_events_failed_total[1m])

# Failure ratio (failed / enqueued)
rate(worker_events_failed_total[1m])
  / rate(worker_events_enqueued_total[1m])
```

**Database Connection Pool**

```promql
# Pool utilization (fraction of max connections in use)
db_pool_acquired_conns / db_pool_max_conns

# Current connection breakdown
db_pool_acquired_conns
db_pool_idle_conns
db_pool_total_conns
```

### Swagger UI

Interactive API documentation is available at:

```
http://localhost:8080/swagger/index.html
```

The raw OpenAPI 3.0 spec is served at `GET /openapi.yaml` and embedded into the binary at build time via `docs/embed.go`.
