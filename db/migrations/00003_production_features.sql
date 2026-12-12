-- +goose Up

-- 1. Presets (reusable generation & LLM configuration profiles)
CREATE TABLE generation_presets (
    id                  BIGSERIAL PRIMARY KEY,
    name                TEXT NOT NULL UNIQUE,
    description         TEXT,
    is_default          BOOLEAN NOT NULL DEFAULT false,
    llm_provider        TEXT,                   -- NULL/empty = server default; 'ollama' | 'openai' | 'codex_cli' | 'mock'
    llm_model           TEXT,
    llm_cheap_model     TEXT,
    temperature         REAL,
    tone                TEXT,
    target_audience     TEXT,
    min_words           INT,
    max_words           INT,
    enable_llm_judge    BOOLEAN NOT NULL DEFAULT true,
    extra_instructions  TEXT,
    restrictions        TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO generation_presets (
    name, description, is_default, tone, target_audience, min_words, max_words, enable_llm_judge, extra_instructions, restrictions
) VALUES
(
    'SEO-блог (Стандарт)',
    'Сбалансированная информационная SEO-статья с проверкой качества LLM-судьёй.',
    true,
    'Экспертный, понятный и доброжелательный, без канцеляризмов',
    'Широкая аудитория, ищущая практическое руководство и ответы на вопросы',
    500, 1500, true,
    'Добавляй структурированные списки, практические советы и блок ответов на частые вопросы.',
    'Не выдумывать цены, статистику, исследования и несуществующие факты.'
),
(
    'Экспертный лонгрид',
    'Глубокая подробная статья с пошаговыми разборами, сравнениями и повышенным объёмом.',
    false,
    'Профессиональный, аналитический, с опорой на факты и практику',
    'Вдумчивые читатели и клиенты, сравнивающие варианты перед принятием решения',
    1200, 2800, true,
    'Раскрывай тему максимально подробно: критерии выбора, плюсы и минусы, пошаговые алгоритмы и разбор типовых ошибок.',
    'Строго опираться только на факты из брифа и контекста бренда. Никакой воды.'
),
(
    'Быстрый черновик (Локальная Ollama)',
    'Быстрая и бесплатная генерация на локальной Ollama без LLM-судьи (только программный SEO-аудит).',
    false,
    'Простой, живой и лаконичный',
    'Читатели блога, которым нужен быстрый и структурированный ответ',
    400, 1000, false,
    'Пиши короткие абзацы и чёткие подзаголовки.',
    'Не выдумывать цены и контакты.'
);

UPDATE generation_presets SET llm_provider = 'ollama' WHERE name = 'Быстрый черновик (Локальная Ollama)';

-- 2. Reusable Brand / Domain Contexts for the LLM
CREATE TABLE model_contexts (
    id          BIGSERIAL PRIMARY KEY,
    site_id     BIGINT REFERENCES sites(id) ON DELETE CASCADE, -- NULL = global context usable for any site
    name        TEXT NOT NULL,
    category    TEXT NOT NULL DEFAULT 'facts'
                CHECK (category IN ('brand_voice', 'facts', 'products', 'restrictions', 'custom')),
    content     TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX model_contexts_site_id_idx ON model_contexts (site_id);

-- 3. Extend jobs table for cancel, approval, undo delay, idempotency, presets, custom seeds
ALTER TABLE jobs DROP CONSTRAINT IF EXISTS jobs_status_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_status_check
    CHECK (status IN ('pending', 'crawling', 'collecting_keywords',
                      'planning', 'awaiting_approval', 'generating', 'done', 'failed', 'cancelled'));

ALTER TABLE jobs
    ADD COLUMN start_after       TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN require_approval  BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN custom_seeds      JSONB,
    ADD COLUMN preset_id         BIGINT REFERENCES generation_presets(id) ON DELETE SET NULL,
    ADD COLUMN llm_config        JSONB,
    ADD COLUMN idempotency_key   TEXT,
    ADD COLUMN cancelled_at      TIMESTAMPTZ;

CREATE UNIQUE INDEX jobs_idempotency_key_idx ON jobs (idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX jobs_site_active_idx ON jobs (site_id) WHERE status NOT IN ('done', 'failed', 'cancelled');

-- 4. Many-to-many link between jobs and selected model contexts
CREATE TABLE job_contexts (
    job_id      BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    context_id  BIGINT NOT NULL REFERENCES model_contexts(id) ON DELETE CASCADE,
    PRIMARY KEY (job_id, context_id)
);

-- 5. Extend articles status check + feedback column for manual regeneration
ALTER TABLE articles DROP CONSTRAINT IF EXISTS articles_status_check;
ALTER TABLE articles ADD CONSTRAINT articles_status_check
    CHECK (status IN ('pending', 'brief_ready', 'generated',
                      'checked', 'published', 'failed', 'cancelled'));

ALTER TABLE articles
    ADD COLUMN regen_feedback TEXT;

-- 6. Article version snapshots for history & 1-click restore
CREATE TABLE article_versions (
    id                BIGSERIAL PRIMARY KEY,
    article_id        BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    version_num       INT NOT NULL,
    title             TEXT,
    meta_title        TEXT,
    meta_description  TEXT,
    body              TEXT,
    brief             JSONB,
    qc_report         JSONB,
    reason            TEXT NOT NULL DEFAULT 'generated', -- 'generated' | 'qc_retry' | 'manual_regenerate' | 'before_restore'
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (article_id, version_num)
);

CREATE INDEX article_versions_article_id_idx ON article_versions (article_id);

-- 7. Structured audit / timeline log for jobs
CREATE TABLE job_events (
    id          BIGSERIAL PRIMARY KEY,
    job_id      BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    article_id  BIGINT REFERENCES articles(id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL,
    message     TEXT NOT NULL,
    metadata    JSONB,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX job_events_job_id_idx ON job_events (job_id, id);

-- +goose Down

DROP TABLE IF EXISTS job_events;
DROP TABLE IF EXISTS article_versions;

ALTER TABLE articles DROP COLUMN IF EXISTS regen_feedback;
ALTER TABLE articles DROP CONSTRAINT IF EXISTS articles_status_check;
ALTER TABLE articles ADD CONSTRAINT articles_status_check
    CHECK (status IN ('pending', 'brief_ready', 'generated', 'checked', 'published', 'failed'));

DROP TABLE IF EXISTS job_contexts;

DROP INDEX IF EXISTS jobs_site_active_idx;
DROP INDEX IF EXISTS jobs_idempotency_key_idx;

ALTER TABLE jobs
    DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS idempotency_key,
    DROP COLUMN IF EXISTS llm_config,
    DROP COLUMN IF EXISTS preset_id,
    DROP COLUMN IF EXISTS custom_seeds,
    DROP COLUMN IF EXISTS require_approval,
    DROP COLUMN IF EXISTS start_after;

ALTER TABLE jobs DROP CONSTRAINT IF EXISTS jobs_status_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_status_check
    CHECK (status IN ('pending', 'crawling', 'collecting_keywords',
                      'planning', 'generating', 'done', 'failed'));

DROP TABLE IF EXISTS model_contexts;
DROP TABLE IF EXISTS generation_presets;
