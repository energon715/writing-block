-- name: ListPresets :many
SELECT * FROM generation_presets
ORDER BY is_default DESC, id ASC;

-- name: GetPreset :one
SELECT * FROM generation_presets
WHERE id = $1;

-- name: GetDefaultPreset :one
SELECT * FROM generation_presets
WHERE is_default = true
ORDER BY id ASC
LIMIT 1;

-- name: CreatePreset :one
INSERT INTO generation_presets (
    name, description, is_default,
    llm_provider, llm_model, llm_cheap_model, temperature,
    tone, target_audience, min_words, max_words,
    enable_llm_judge, extra_instructions, restrictions
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: UpdatePreset :one
UPDATE generation_presets
SET name = $2,
    description = $3,
    is_default = $4,
    llm_provider = $5,
    llm_model = $6,
    llm_cheap_model = $7,
    temperature = $8,
    tone = $9,
    target_audience = $10,
    min_words = $11,
    max_words = $12,
    enable_llm_judge = $13,
    extra_instructions = $14,
    restrictions = $15,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ClearDefaultPresets :exec
UPDATE generation_presets
SET is_default = false
WHERE is_default = true;

-- name: DeletePreset :exec
DELETE FROM generation_presets
WHERE id = $1;
