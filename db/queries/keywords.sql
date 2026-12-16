-- name: UpsertKeyword :one
INSERT INTO keywords (job_id, phrase, shows, freq_group, intent, score, is_excluded, embedding)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (job_id, phrase) DO UPDATE
SET shows = EXCLUDED.shows,
    freq_group = EXCLUDED.freq_group,
    intent = COALESCE(EXCLUDED.intent, keywords.intent),
    score = EXCLUDED.score,
    is_excluded = EXCLUDED.is_excluded,
    embedding = COALESCE(EXCLUDED.embedding, keywords.embedding)
RETURNING *;

-- name: ListKeywordsByJob :many
SELECT * FROM keywords
WHERE job_id = $1
ORDER BY score DESC NULLS LAST, shows DESC;

-- name: AssignKeywordCluster :exec
UPDATE keywords
SET cluster_id = $2,
    is_main = $3
WHERE id = $1;

-- name: ListKeywordsByCluster :many
SELECT * FROM keywords
WHERE cluster_id = $1
ORDER BY is_main DESC, score DESC NULLS LAST, shows DESC;

-- name: GetWordstatCache :one
SELECT seed, response, created_at
FROM wordstat_cache
WHERE seed = $1;

-- name: UpsertWordstatCache :exec
INSERT INTO wordstat_cache (seed, response, created_at)
VALUES ($1, $2, now())
ON CONFLICT (seed) DO UPDATE
SET response = EXCLUDED.response,
    created_at = now();
