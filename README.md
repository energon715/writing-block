# Unblo (`unblo-service`) — сервис автоматической генерации SEO-статей

Микросервисная система на Go поверх Postgres 17 + `pgvector` с React/Vite веб-интерфейсом, внутренним взаимодействием по **gRPC** и единой точкой входа через **Nginx**.

## Структура репозитория
```text
backend/                 # Go-модуль unblo-service
  cmd/
    api/                 # Core HTTP REST API, SSE, Swagger, /health, /readyz
    worker/              # Core пул воркеров (FOR UPDATE SKIP LOCKED + gRPC-клиенты)
    crawler/             # gRPC-сервис краулинга (SSRF-защита, без доступа к БД/ключам)
    keywords/            # gRPC-сервис семантики (Wordstat v2, singleflight, TTL-кэш)
    mcp/                 # Опциональный локальный MCP stdio JSON-RPC 2.0 адаптер
  proto/                 # .proto контракты (unblo.crawler.v1, unblo.keywords.v1)
  db/                    # миграции goose и SQL-запросы sqlc
  internal/              # бизнес-логика, gen/ (protobuf), grpckit/ (interceptors, retry)
  prompts/               # встроенные шаблоны промптов
  testdata/              # фикстуры для тестов и mock-режима
  Dockerfile
frontend/                # React 19 + Vite + Tailwind v4 SPA
deploy/
  nginx/                 # nginx.conf (SPA, reverse proxy, SSE), security headers, Dockerfile
integrations/n8n/        # готовый воркфлоу для n8n
docker-compose.yml       # изолированный стек: наружу открыт только Nginx (:8080 -> 80)
docker-compose.dev.yml   # dev-override: открывает Postgres только на 127.0.0.1:5432
Makefile                 # быстрые команды (`make help`)
```

## Архитектура и изоляция сетей
```text
Internet ──▶ [nginx :8080→80]  (единственный открытый порт; SPA static + proxy + SSE)
                   │ edge_net
                   ▼
             [core-api] ◀────── data_net (internal) ──────▶ [postgres + pgvector]
                   │ (очередь FOR UPDATE SKIP LOCKED)              ▲
                   ▼                                               │
             [core-worker] ────────────────────────────────────────┘
               │       │ internal_net (internal, gRPC + x-internal-token + x-request-id)
               ▼       ▼
      [crawler-svc]  [keywords-svc]  ──▶ egress_net (только нужные сервисы)
```

### Почему выделены именно эти сервисы
- **`nginx` (Edge):** единственный контейнер с `ports:`. Отдаёт `frontend/dist` (`gzip`, `immutable` кэш для `/assets/`, SPA fallback `try_files`), проксирует `/api/`, `/health`, `/readyz`, `/swagger`, `/openapi.yaml` на `api:8080`, отключает буферизацию для **SSE** (`/api/v1/jobs/{id}/stream`) и пробрасывает `X-Request-ID` / `X-Forwarded-For` (`TRUST_PROXY=true`).
- **`crawler-svc` (`cmd/crawler`, gRPC `:9091`):** единственный сервис, который ходит по произвольным недоверенным URL (`robots.txt`, `sitemap.xml`, HTML, SSRF-защита). Изолирован без доступа к Postgres и API-ключам; в будущем легко заменить на headless Playwright без пересборки ядра.
- **`keywords-svc` (`cmd/keywords`, gRPC `:9092`):** владеет секретами `WORDSTAT_TOKEN` / `WORDSTAT_FOLDER_ID`, локальным файловым TTL-кэшем (отдельный volume `keywords_cache`, без доступа к основной БД `core`) и `singleflight`-дедупликацией параллельных запросов, чтобы не тратить лишнюю квоту API.
- **`core-api` + `core-worker` (`cmd/api`, `cmd/worker`):** ядро оркестрации, БД `pgvector`, очередь задач, планирование, LLM-роутер, QC, снапшоты версий и SSE. При пустых `CRAWLER_GRPC_ADDR` / `KEYWORDS_GRPC_ADDR` умеют работать in-process (удобно для локального `go run` и unit-тестов).
- **Межсервисная надёжность (`internal/grpckit`):** `x-internal-token` (проверка `crypto/subtle`), проброс `x-request-id` (`job-<id>-<step>`), recovery, `slog`-логирование, `grpc.health.v1` + reflection, идемпотентные ретраи на `Unavailable`/`DeadlineExceeded`/`ResourceExhausted` с exponential backoff + jitter и graceful shutdown.

### Сетевая изоляция в Docker Compose
- В `docker-compose.yml` **ни у одного сервиса кроме `nginx` нет `ports:`** (только `expose:`).
- `db` находится только в `data_net` (`internal: true`) — без выхода в интернет и недоступна для `crawler` / `keywords` / `nginx`.
- `crawler` и `keywords` находятся в `internal_net` + `egress_net` — не видят `db` и не получают `DATABASE_URL` / `OPENAI_API_KEY`.

## Быстрый старт

### 1. Конфигурация
```bash
cp .env.example .env
# Заполните POSTGRES_PASSWORD, INTERNAL_AUTH_TOKEN, при необходимости OPENAI_* и WORDSTAT_*
```

### 2. Запуск всего стека через Docker Compose (рекомендуется)
```bash
make up          # наружу открыт только Nginx (http://localhost:8080); миграции применяются автоматически
# или для локальной разработки с доступом к Postgres на 127.0.0.1:5432:
make up-dev
```

При старте one-shot контейнер `migrate` автоматически применяет встроенные `goose`-миграции до запуска `api` и `worker`. Проверить готовность всех сервисов:
```bash
curl -s http://localhost:8080/readyz
```
- Веб-интерфейс: `http://localhost:8080`
- Swagger UI: `http://localhost:8080/swagger/`

### Чек-лист перед публичным деплоем
1. Задать в `.env` надёжные значения `POSTGRES_PASSWORD`, `INTERNAL_AUTH_TOKEN` (`openssl rand -hex 32`) и `API_KEY` (`openssl rand -hex 24`).
2. Оставить `APP_ENV=production` (включает JSON-логи и запрещает старт gRPC-сервисов без `INTERNAL_AUTH_TOKEN`).
3. Ограничить `CORS_ALLOWED_ORIGINS` своим доменом и при необходимости выставить `SWAGGER_ENABLED=false`.
4. Настроить HTTPS с сертификатом (шаблон в [`deploy/nginx/nginx-tls.conf.example`](./deploy/nginx/nginx-tls.conf.example)) и выставить `PUBLIC_PORT` / `443`.
5. После выкладки прогнать `WRITE_PACE_SEC=4 ./deploy/scripts/e2e_smoke.sh` (траты на API `$0.00`).

### 3. Локальный запуск без Docker (in-process или с отдельными gRPC-процессами)
```bash
make db-up
make migrate
make run-api      # :8080 (раздаёт frontend/dist при наличии)
make run-worker   # in-process, либо задайте CRAWLER_GRPC_ADDR=localhost:9091 KEYWORDS_GRPC_ADDR=localhost:9092
# опционально в отдельных терминалах:
make run-crawler
make run-keywords
```

## Основные эндпоинты
- `GET /health` — liveness-проверка API и Postgres
- `GET /readyz` — readiness-проверка Postgres + `grpc.health.v1` сервисов `crawler` и `keywords`
- `POST /api/v1/jobs` — создать задание (`url`, `articles_count`, `preset_id`, `context_ids`, `llm_override`, `custom_seeds`, `require_approval`, `Idempotency-Key`)
- `GET /api/v1/jobs/{id}` — статус задания и потраченная сумма (`total_cost_usd`)
- `GET /api/v1/jobs/{id}/stream` — SSE-поток прогресса (проксируется через Nginx без буферизации)
- `POST /api/v1/jobs/{id}/{cancel,retry,approve,archive,unarchive}` и `POST /api/v1/jobs/archive-completed` — управление очередью и архивом
- `GET /api/v1/articles` — глобальный журнал статей (поиск `q`, `status`, `archived`, пагинация)
- `GET /api/v1/articles/{id}` — статья (Markdown, метатеги, бриф, QC, снапшоты)
- `GET /api/v1/articles/{id}/context` и `PUT /api/v1/articles/{id}/draft` — режим «агент-писатель»
- `GET /api/v1/presets`, `GET/POST /api/v1/contexts` — шаблоны настроек и контексты бренда

## Локальный MCP-сервер (`unblo-mcp`)
Stdio JSON-RPC 2.0 сервер (`backend/cmd/mcp`, `backend/internal/mcpserver`), работающий поверх REST API (через Nginx `http://localhost:8080`, прямой доступ к БД ему не нужен).

```bash
make build   # собирает ./bin/unblo-{api,worker,crawler,keywords,mcp}
```

```json
{
  "mcpServers": {
    "unblo": {
      "command": "/АБСОЛЮТНЫЙ/ПУТЬ/ДО/writing-block/bin/unblo-mcp",
      "env": {
        "UNBLO_API_URL": "http://localhost:8080",
        "UNBLO_API_KEY": ""
      }
    }
  }
}
```
15 инструментов (`list_presets_and_contexts`, `add/update/delete_brand_context`, `create_seo_job`, `list_jobs`, `get_job_status`, `manage_job`, `delete_job`, `get_job_keywords`, `search_articles`, `get_article`, `regenerate_article`, `get_article_writing_context`, `submit_article_draft`) и 3 ресурса (`unblo://stats`, `unblo://presets`, `unblo://contexts`).

## Интеграция с n8n
Готовый воркфлоу лежит в [`integrations/n8n/`](./integrations/n8n/README.md) (`unblo-publish-pipeline.json`).

## Тесты и генерация кода
```bash
make test              # unit-тесты backend с -race (включая gRPC, singleflight, FileCache)
make test-integration  # интеграционные, E2E и стресс-тесты (-tags=integration)
make web-test          # unit-тесты роутера фронтенда
make proto             # перегенерация protobuf/gRPC из backend/proto/
make sqlc              # перегенерация Go-кода из SQL-запросов
```
