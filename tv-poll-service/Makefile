APP := tv-poll-service
HTTP_ADDR ?= :8080
ADMIN_TOKEN ?= changeme

.PHONY: run build tidy test up down logs

run:
	HTTP_ADDR=$(HTTP_ADDR) ADMIN_TOKEN=$(ADMIN_TOKEN) go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

tidy:
	go mod tidy

test:
	go test ./...

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f app
