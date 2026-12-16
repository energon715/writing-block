# Unblo (`writing-block`) — сервис автоматической генерации SEO-статей

Модульный монолит на Go поверх Postgres 17 + `pgvector` с React/Vite веб-интерфейсом.

## Архитектура точек входа (`cmd/`)
В репозитории 3 бинарника:
- **`cmd/api` *(обязательная часть ядра)*** — HTTP REST API (`/api/v1/...`), SSE-поток прогресса, OpenAPI/Swagger (`/swagger/`) и раздача собранного фронтенда (`web/dist`).
- **`cmd/worker` *(обязательная часть ядра)*** — фоновый пул воркеров (`FOR UPDATE SKIP LOCKED`), выполняющий краулинг, сбор Вордстата, кластеризацию, генерацию статей, QC и webhook-публикацию. Без запущенного `worker` задания остаются в очереди `pending`.
- **`cmd/mcp` *(опциональный CLI-адаптер)*** — локальный MCP stdio JSON-RPC 2.0 сервер (`unblo-mcp`), позволяющий управлять сервисом и писать статьи напрямую из AI-клиентов (Antigravity, Claude Code, Cursor, Codex).

> Быстрые команды собраны в [`Makefile`](./Makefile) (`make help`, `make up`, `make migrate`, `make build`, `make run-api`, `make run-worker`, `make test`, `make test-integration`).

### Пайплайн генерации
1. Принимает URL сайта и количество статей через REST API (`POST /api/v1/jobs`).
2. Краулит сайт (`robots.txt`, `sitemap.xml`, HTML через `goquery`, защита от SSRF на уровне URL и `net.Dialer.Control`).
3. Извлекает затравки (seeds), расширяет семантическое ядро через **Яндекс.Вордстат API** (или мок-фикстуры), определяет частотность (ВЧ/СЧ/НЧ), интент и score.
4. Кластеризует ключи по эмбеддингам и отсекает темы-дубли через `pgvector` против страниц сайта и уже написанных статей.
5. Генерирует бриф (JSON) → статью (Markdown + meta-теги) → проверяет качество (`goldmark` + LLM-судья, одна авто-перегенерация при провале) → отдаёт через API и (опционально) webhook.

## Быстрый старт

### 1. База данных и миграции
```bash
docker compose up -d db
set -a && source .env && set +a
goose up
```

### 2. Локальная Ollama (опционально, через Docker)
```bash
docker compose --profile ollama up -d
docker compose exec ollama ollama pull qwen2.5:7b
docker compose exec ollama ollama pull nomic-embed-text
```

### 3. Внешняя нейронка (OpenAI / OpenRouter / DeepSeek / Gemini)
Заполните в `.env`:
```env
LLM_PROVIDER=ollama
LLM_FALLBACK_PROVIDERS=openai
OPENAI_BASE_URL=https://openrouter.ai/api/v1   # или https://api.openai.com/v1
OPENAI_API_KEY=sk-...
OPENAI_MODEL=openai/gpt-4o-mini
```
Если хотите использовать внешнюю нейронку как основную — поставьте `LLM_PROVIDER=openai` и `LLM_FALLBACK_PROVIDERS=ollama`. Для тестирования без ключей и Ollama можно поставить `LLM_PROVIDER=mock`.

### 4. Яндекс.Вордстат
Когда получите OAuth-токен для API Яндекс.Вордстата (`https://api.wordstat.yandex.net/v1/topRequests`), укажите в `.env`:
```env
KEYWORDS_SOURCE=wordstat
WORDSTAT_TOKEN=ваш_oauth_токен
WORDSTAT_REGIONS=213
```
Ответы автоматически кэшируются в таблице `wordstat_cache`.

### 5. Запуск сервисов
В двух терминалах:
```bash
go run ./cmd/api
go run ./cmd/worker
```

Swagger UI: `http://localhost:8080/swagger/`

## Основные эндпоинты
- `GET /health` — проверка состояния сервиса и БД
- `POST /api/v1/jobs` — создать задание (`url`, `articles_count`, `preset_id`, `context_ids`, `provider`, `custom_seeds`, `require_approval`, `idempotency_key`)
- `GET /api/v1/jobs/{id}` — статус задания и потраченная сумма (`total_cost_usd`)
- `GET /api/v1/jobs/{id}/stream` — SSE-поток прогресса в реальном времени
- `POST /api/v1/jobs/{id}/{cancel,retry,approve,archive,unarchive}` и `POST /api/v1/jobs/archive-completed` — управление очередью и архивом
- `GET /api/v1/articles` — глобальный журнал всех сгенерированных статей (поиск `q`, `status`, `archived`, пагинация)
- `GET /api/v1/articles/{id}` — полная статья (текст Markdown, метатеги, бриф, отчёт QC, снапшоты версий)
- `GET /api/v1/presets`, `GET/POST /api/v1/contexts` — шаблоны настроек и контексты бренда

## Локальный MCP-сервер (`unblo-mcp`)
Для подключения Unblo к AI-клиентам (**Antigravity**, **Claude Code**, **Cursor**, **Codex**, **OpenCode**) в репозитории есть stdio JSON-RPC 2.0 MCP-сервер (`cmd/mcp`, `internal/mcpserver`), который работает поверх локального REST API.

### Сборка бинарника
```bash
go build -o bin/unblo-mcp ./cmd/mcp
```

### Конфигурация MCP-клиента
Убедитесь, что `cmd/api` и `cmd/worker` запущены (по умолчанию `http://localhost:8080`), и добавьте сервер в конфиг клиента:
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
> Если в `.env` задан `API_KEY`, укажите его же в `UNBLO_API_KEY`.

### Доступные MCP-инструменты (15) и ресурсы (3)
- **Tools:** `list_presets_and_contexts`, `add_brand_context`, `update_brand_context`, `delete_brand_context`, `create_seo_job`, `list_jobs`, `get_job_status`, `manage_job` (`approve`/`cancel`/`retry`/`archive`/`unarchive`), `delete_job`, `get_job_keywords`, `search_articles`, `get_article`, `regenerate_article`, **`get_article_writing_context`**, **`submit_article_draft`** (режим «агент-писатель»: AI-клиент сам пишет статью по семантике Вордстата и фактам сайта и заливает её в Unblo с автоматическим программным QC, снапшотом и Webhook-публикацией).
- **Resources:** `unblo://stats`, `unblo://presets`, `unblo://contexts`.

> При деплое за reverse-proxy (Nginx/Caddy) задайте в серверном `.env` переменную `TRUST_PROXY=true`, чтобы rate limiter считывал реальный IP клиента из `X-Forwarded-For` / `X-Real-IP` (по умолчанию `false` — заголовки игнорируются для защиты от спуфинга).

## Интеграция с n8n (автоматизация публикаций и расписание)
В папке [`integrations/n8n/`](./integrations/n8n/README.md) лежит готовый шаблон воркфлоу `unblo-publish-pipeline.json` (импорт в 1 клик): приём статей из Unblo по Webhook (`Idempotency-Key`), фильтрация по `QC >= 7.5`, публикация в CMS / Telegram и автозапуск заданий по расписанию через `POST /api/v1/jobs`.

## Тесты
```bash
make test              # быстрые unit-тесты с -race (без БД)
make test-integration  # интеграционные, E2E и стресс-тесты (-tags=integration)
```
