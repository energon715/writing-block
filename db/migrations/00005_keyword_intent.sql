-- +goose Up

ALTER TABLE keywords
    ADD COLUMN IF NOT EXISTS intent TEXT;

-- +goose Down

ALTER TABLE keywords
    DROP COLUMN IF EXISTS intent;
