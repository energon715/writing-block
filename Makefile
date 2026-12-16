.PHONY: help up up-dev down logs db-up migrate sqlc proto fmt vet test test-integration build web-build web-test web-dev run-api run-worker run-crawler run-keywords run-mcp clean

help: ## Показать список команд
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

up: ## Собрать и поднять весь стек (nginx + migrate + api + worker + crawler + keywords + db)
	docker compose build api nginx && docker compose up -d

up-dev: ## Поднять весь стек + открыть Postgres на 127.0.0.1:5432 для локальных утилит
	docker compose -f docker-compose.yml -f docker-compose.dev.yml build api nginx && docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d

db-up: ## Поднять только Postgres на 127.0.0.1:5432 (для локального go run)
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d db

down: ## Остановить Docker-контейнеры
	docker compose -f docker-compose.yml -f docker-compose.dev.yml down

logs: ## Смотреть логи всех сервисов
	docker compose logs -f --tail=100

migrate: ## Применить миграции БД (goose up)
	bash -c 'set -a && [ -f .env ] && source .env; set +a && goose -dir backend/db/migrations up'

sqlc: ## Перегенерировать Go-код из SQL-запросов
	cd backend && sqlc generate

proto: ## Перегенерировать Go и gRPC код из backend/proto/*.proto
	cd backend && PATH="$$(go env GOPATH)/bin:$$PATH" protoc -I proto \
		--go_out=internal/gen --go_opt=paths=source_relative \
		--go-grpc_out=internal/gen --go-grpc_opt=paths=source_relative \
		proto/crawler/v1/crawler.proto proto/keywords/v1/keywords.proto

fmt: ## Отформатировать Go-код
	cd backend && gofmt -w .

vet: ## Проверить Go-код через go vet
	cd backend && go vet ./...

test: ## Быстрые unit-тесты backend (без БД и внешних API)
	cd backend && go test -race -count=1 ./...

test-integration: ## Полные интеграционные, E2E и стресс-тесты (нужен Postgres)
	bash -c 'set -a && [ -f .env ] && source .env; set +a && cd backend && go test -tags=integration -race -count=1 ./...'

web-test: ## Юнит-тесты фронтенда
	cd frontend && npm test

web-build: ## Собрать фронтенд (frontend/dist)
	cd frontend && npm run build

web-dev: ## Запустить Vite dev-сервер
	cd frontend && npm run dev

build: ## Собрать бинарники всех сервисов в ./bin/
	mkdir -p bin
	cd backend && go build -o ../bin/unblo-api ./cmd/api
	cd backend && go build -o ../bin/unblo-worker ./cmd/worker
	cd backend && go build -o ../bin/unblo-crawler ./cmd/crawler
	cd backend && go build -o ../bin/unblo-keywords ./cmd/keywords
	cd backend && go build -o ../bin/unblo-migrate ./cmd/migrate
	cd backend && go build -o ../bin/unblo-mcp ./cmd/mcp

run-api: ## Запустить core API локально
	cd backend && go run ./cmd/api

run-worker: ## Запустить core worker локально
	cd backend && go run ./cmd/worker

run-crawler: ## Запустить crawler gRPC-сервис локально (:9091)
	cd backend && go run ./cmd/crawler

run-keywords: ## Запустить keywords gRPC-сервис локально (:9092)
	cd backend && go run ./cmd/keywords

run-mcp: ## Запустить локальный MCP stdio-сервер
	cd backend && go run ./cmd/mcp

clean: ## Удалить собранные бинарники
	rm -rf bin backend/bin
