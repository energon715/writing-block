-- Схема БД для системы генерации SEO-статей.
-- Требует расширение pgvector (docker-образ pgvector/pgvector:pg17).

CREATE EXTENSION IF NOT EXISTS vector;

-- Сайт хранится один раз и переиспользуется между заданиями.
CREATE TABLE sites (
    id          BIGSERIAL PRIMARY KEY,
    host        TEXT NOT NULL UNIQUE,   -- нормализованный хост: smile-dent.ru
    url         TEXT NOT NULL,          -- исходный URL, с которого начинали обход
    crawled_at  TIMESTAMPTZ,            -- NULL = ещё не парсили; старше N дней = парсить заново
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Задание: "сгенерируй N статей для сайта". Воркер проводит его по статусам.
CREATE TABLE jobs (
    id              BIGSERIAL PRIMARY KEY,
    site_id         BIGINT NOT NULL REFERENCES sites(id),
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'crawling', 'collecting_keywords',
                                      'planning', 'generating', 'done', 'failed')),
    articles_count  INT NOT NULL CHECK (articles_count > 0),
    requirements    TEXT,                   -- доп. требования от пользователя
    attempts        INT NOT NULL DEFAULT 0,
    last_error      TEXT,
    locked_until    TIMESTAMPTZ,            -- "аренда" задания воркером; истекла = воркер умер, можно забрать
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Воркер ищет незавершённые задания; частичный индекс не тащит в себя done/failed.
CREATE INDEX jobs_active_idx ON jobs (status) WHERE status NOT IN ('done', 'failed');

-- Спарсенные страницы сайта: источник фактов для статей и база для поиска дублей.
CREATE TABLE pages (
    id           BIGSERIAL PRIMARY KEY,
    site_id      BIGINT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    url          TEXT NOT NULL,
    status_code  INT NOT NULL,
    title        TEXT,
    h1           TEXT,
    description  TEXT,
    content      TEXT,                  -- очищенный текст страницы без HTML
    embedding    vector(1536),          -- размерность зависит от модели эмбеддингов
    crawled_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, url)
);

-- Кластер = группа запросов с одним смыслом = одна будущая статья.
CREATE TABLE clusters (
    id          BIGSERIAL PRIMARY KEY,
    job_id      BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,          -- "Уход за имплантами"
    intent      TEXT CHECK (intent IN ('informational', 'commercial', 'navigational')),
    score       REAL,                   -- суммарная важность кластера, по ней выбираем топ-N
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX clusters_job_id_idx ON clusters (job_id);

-- Сырые запросы из Wordstat с нашими метриками.
CREATE TABLE keywords (
    id           BIGSERIAL PRIMARY KEY,
    job_id       BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    cluster_id   BIGINT REFERENCES clusters(id) ON DELETE SET NULL,  -- NULL = ещё не кластеризован
    phrase       TEXT NOT NULL,
    shows        INT NOT NULL,          -- показы в месяц по Wordstat
    freq_group   TEXT CHECK (freq_group IN ('high', 'mid', 'low')),  -- ВЧ / СЧ / НЧ
    score        REAL,                  -- коэффициент важности 0..1
    is_main      BOOLEAN NOT NULL DEFAULT false,  -- главный ключ своего кластера
    is_excluded  BOOLEAN NOT NULL DEFAULT false,  -- отсечён как нерелевантный
    embedding    vector(1536),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (job_id, phrase)
);

CREATE INDEX keywords_cluster_id_idx ON keywords (cluster_id);

-- Статья по кластеру. У каждой свой статус, чтобы падение одной не роняло остальные.
CREATE TABLE articles (
    id                BIGSERIAL PRIMARY KEY,
    job_id            BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    cluster_id        BIGINT NOT NULL UNIQUE REFERENCES clusters(id),  -- один кластер = одна статья
    status            TEXT NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'brief_ready', 'generated',
                                        'checked', 'published', 'failed')),
    brief             JSONB,            -- ТЗ: ключи, ЦА, тон, структура, факты с сайта
    title             TEXT,             -- H1 статьи
    meta_title        TEXT,
    meta_description  TEXT,
    body              TEXT,             -- текст статьи в Markdown
    qc_report         JSONB,            -- результаты проверки качества
    attempts          INT NOT NULL DEFAULT 0,
    last_error        TEXT,
    embedding         vector(1536),     -- для сверки новых тем с уже написанными статьями
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX articles_job_id_idx ON articles (job_id);

-- Лог каждого вызова модели: отладка генерации и учёт стоимости.
CREATE TABLE llm_calls (
    id                 BIGSERIAL PRIMARY KEY,
    job_id             BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    article_id         BIGINT REFERENCES articles(id) ON DELETE CASCADE,  -- NULL для шагов уровня задания
    step               TEXT NOT NULL,   -- 'extract_seeds', 'clustering', 'brief', 'generate', 'qc'
    provider           TEXT NOT NULL,   -- 'openai', 'ollama', 'codex_cli'
    model              TEXT NOT NULL,
    prompt             TEXT NOT NULL,
    response           TEXT,
    prompt_tokens      INT,
    completion_tokens  INT,
    cost_usd           NUMERIC(10, 6),
    duration_ms        INT,
    error              TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX llm_calls_job_id_idx ON llm_calls (job_id);
CREATE INDEX llm_calls_article_id_idx ON llm_calls (article_id);
