# ── Base: shared Go toolchain + system deps ───────────────────────────────────
# CGO-enabled so unit/integration tests with -race work in dev/CI
FROM golang:1.26.0-alpine AS base

RUN apk add --no-cache ca-certificates gcc musl-dev

# Install migrate CLI (used by `make migrate` inside the container)
RUN go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

WORKDIR /app

# ── Dev: thin wrapper around base ─────────────────────────────────────────────
# Source code is bind-mounted by compose.yaml; nothing to copy here.
# Container stays alive via tail; the app is started explicitly with `make run`
# (docker compose exec app go run ./cmd/app/main.go) in the foreground.
FROM base AS dev
CMD ["tail", "-f", "/dev/null"]

# ── Builder: compile static binary for production ─────────────────────────────
FROM base AS builder

COPY . .

# CGO_ENABLED=0 → fully static binary, no libc dependency at runtime
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/event-service ./cmd/app/main.go

# ── Production: minimal runtime image ─────────────────────────────────────────
FROM alpine:3.21 AS prod

RUN apk add --no-cache ca-certificates

# Copy migrate CLI (needed if the prod entrypoint/compose runs migrations)
COPY --from=builder /go/bin/migrate /usr/local/bin/migrate

COPY --from=builder /bin/event-service /usr/local/bin/event-service

# Migrations are applied at deploy time, not baked into the binary
COPY --from=builder /app/migrations /app/migrations

WORKDIR /app

ARG APP_PORT=8080
EXPOSE ${APP_PORT}

CMD ["/usr/local/bin/event-service"]
