-- +goose Up

ALTER TABLE jobs
    ADD COLUMN archived_at TIMESTAMPTZ;

CREATE INDEX jobs_archived_at_idx ON jobs (archived_at, created_at DESC);

ALTER TABLE articles
    ADD COLUMN archived_at TIMESTAMPTZ;

CREATE INDEX articles_archived_at_idx ON articles (archived_at, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS articles_archived_at_idx;
ALTER TABLE articles DROP COLUMN IF EXISTS archived_at;

DROP INDEX IF EXISTS jobs_archived_at_idx;
ALTER TABLE jobs DROP COLUMN IF EXISTS archived_at;
