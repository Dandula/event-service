# Event Ingestion & Processing Service

A service for ingesting and processing user activity events (login, purchase, page_view, download, subscription, etc.).

## Tech Stack

- **Go 1.26** — application language
- **Gin** — HTTP framework
- **PostgreSQL 18** — event storage
- **pgx/v5** — PostgreSQL driver
- **Docker Compose** — local environment

## Project Structure

```
cmd/app/main.go           — entrypoint
internal/config/          — configuration loading from environment variables
internal/domain/          — domain models (Event)
pkg/logger/               — slog wrapper
docker/app/Dockerfile     — application Dockerfile
compose.yaml              — Docker Compose (app + db)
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
DB_URL=postgres://app:secret@db:5432/app?sslmode=disable

# docker
POSTGRES_DB=app
POSTGRES_USER=app
POSTGRES_PASSWORD=secret

EXTERNAL_APP_PORT=8080
EXTERNAL_POSTGRES_PORT=5432
```

2. Start the services:

```bash
docker compose up --build
```

The application will be available at `http://localhost:8080`.

3. Verify it's running:

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

4. Stop the services:

```bash
docker compose down
```

To also remove the database volume:

```bash
docker compose down -v
```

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

## Environment Variables

| Variable                 | Description                       | Default  |
|--------------------------|-----------------------------------|----------|
| `APP_PORT`               | HTTP server port                  | `8080`   |
| `GIN_MODE`               | Gin mode (`debug` / `release`)    | `debug`  |
| `DB_URL`                 | PostgreSQL connection DSN         | —        |
| `POSTGRES_DB`            | Database name (Docker)            | `app`    |
| `POSTGRES_USER`          | Database user (Docker)            | `app`    |
| `POSTGRES_PASSWORD`      | Database password (Docker)        | `secret` |
| `EXTERNAL_APP_PORT`      | External app port (Docker)        | `8080`   |
| `EXTERNAL_POSTGRES_PORT` | External PostgreSQL port (Docker) | `5432`   |

## API

| Method | Path      | Description           |
|--------|-----------|-----------------------|
| GET    | `/health` | Health-check endpoint |