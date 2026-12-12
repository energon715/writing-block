# Writing Block — сервис автоматической генерации SEO-статей

Модульный монолит на Go (`cmd/api` + `cmd/worker`) поверх Postgres 17 + `pgvector`:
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
- `POST /api/v1/jobs` — создать задание `{ "url": "https://example.com", "articles_count": 3, "requirements": "..." }`
- `GET /api/v1/jobs/{id}` — статус задания и потраченная сумма (`total_cost_usd`)
- `GET /api/v1/jobs/{id}/articles` — список статей задания со статусами
- `GET /api/v1/articles/{id}` — полная статья (текст Markdown, метатеги, бриф, отчёт QC)

## Тесты
```bash
go test -v ./...
```
