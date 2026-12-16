.PHONY: help up down migrate sqlc fmt vet test test-integration build web-build web-dev run-api run-worker run-mcp clean

help: ## Показать список команд
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

up: ## Поднять Postgres (pgvector) в Docker
	docker compose up -d db

down: ## Остановить Docker-контейнеры
	docker compose down

migrate: ## Применить миграции БД (goose up)
	bash -c 'set -a && [ -f .env ] && source .env; set +a && goose up'

sqlc: ## Перегенерировать Go-код из SQL-запросов
	sqlc generate

fmt: ## Отформатировать Go-код (gofmt)
	gofmt -w .

vet: ## Проверить Go-код (go vet)
	go vet ./...

test: ## Быстрые unit-тесты (без БД и внешних API)
	go test -race -count=1 ./...

test-integration: ## Полные интеграционные, E2E и стресс-тесты (нужен Postgres)
	bash -c 'set -a && [ -f .env ] && source .env; set +a && go test -tags=integration -race -count=1 ./...'

web-build: ## Собрать фронтенд (web/dist)
	cd web && npm run build

web-dev: ## Запустить фронтенд в dev-режиме (Vite)
	cd web && npm run dev

build: ## Собрать бинарники api, worker и mcp в ./bin/
	mkdir -p bin
	go build -o bin/unblo-api ./cmd/api
	go build -o bin/unblo-worker ./cmd/worker
	go build -o bin/unblo-mcp ./cmd/mcp

run-api: ## Запустить HTTP API + раздачу web/dist (обязательная часть ядра)
	go run ./cmd/api

run-worker: ## Запустить пул воркеров генерации (обязательная часть ядра)
	go run ./cmd/worker

run-mcp: ## Запустить локальный MCP stdio-сервер (опциональный CLI-адаптер)
	go run ./cmd/mcp

clean: ## Удалить собранные бинарники
	rm -rf bin
