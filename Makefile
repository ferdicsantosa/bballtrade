.PHONY: help docker-up docker-down backend-run backend-test backend-build seed sync-espn import-csv swagger frontend-dev

help:
	@echo "Available targets:"
	@echo "  make docker-up      Start local PostgreSQL via Docker Compose"
	@echo "  make docker-down    Stop local Docker Compose services"
	@echo "  make backend-run    Run Go API server locally"
	@echo "  make backend-test   Run Go unit tests with race detector"
	@echo "  make backend-build  Build Go API binary"
	@echo "  make seed           Seed PostgreSQL with curated NBA teams, players, and historical trades"
	@echo "  make sync-espn      Fetch live NBA rosters, salaries, and stats from ESPN into data/players.json"
	@echo "  make import-csv     Import Basketball-Reference CSVs (STATS=path CONTRACTS=path)"
	@echo "  make swagger        Regenerate Swagger docs"
	@echo "  make frontend-dev   Run Next.js frontend dev server"

docker-up:
	docker compose up -d

docker-down:
	docker compose down

backend-run:
	cd backend && go run ./cmd/api

backend-test:
	cd backend && go test -v -race ./...

backend-build:
	cd backend && CGO_ENABLED=0 go build -o ../bin/bballtrade-api ./cmd/api

seed:
	cd backend && go run ./cmd/seed

sync-espn:
	cd backend && go run ./cmd/syncespn --out=data/players.json --db=false

import-csv:
	cd backend && go run ./cmd/importcsv --stats="$(STATS)" --contracts="$(CONTRACTS)"

swagger:
	cd backend && swag init -g cmd/api/main.go -o ../docs/ --parseDependency --parseInternal

frontend-dev:
	cd frontend && npm run dev
