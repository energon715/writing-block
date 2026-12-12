-- +goose Up

CREATE TABLE wordstat_cache (
    seed        TEXT PRIMARY KEY,
    response    JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE IF EXISTS wordstat_cache;
