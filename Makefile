-include .env

POSTGRES_USER     ?= app
POSTGRES_PASSWORD ?= secret
TEST_DB_URL       ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@db:5432/testdb?sslmode=disable

.PHONY: up down run migrate lint test-unit test-integration test

up:
	docker compose up -d --build

down:
	docker compose down

check-status:
	@if ! docker compose ps --services --filter status=running | grep -q .; then \
		echo "ERROR: Docker Compose project is not running. Run 'make up' first."; \
		exit 1; \
	fi

run: check-status
	docker compose exec app go run ./cmd/app/main.go

migrate: check-status
	docker compose exec app migrate -path migrations -database "$(DB_URL)" up

lint: check-status
	docker compose exec app go vet ./...

test-unit: check-status
	docker compose exec app go test -race \
		./internal/stats/... \
		./internal/service/... \
		./internal/worker/... \
		./internal/transport/...

test-integration: check-status
	docker compose exec -e TEST_DB_URL=$(TEST_DB_URL) app go test -race -timeout 120s ./internal/repository/postgres/...

test: test-unit test-integration
