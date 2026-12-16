-- name: ListContexts :many
SELECT * FROM model_contexts
WHERE (sqlc.narg(site_id)::bigint IS NULL OR site_id IS NULL OR site_id = sqlc.narg(site_id)::bigint)
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category)::text)
ORDER BY site_id NULLS FIRST, id ASC;

-- name: GetContext :one
SELECT * FROM model_contexts
WHERE id = $1;

-- name: CreateContext :one
INSERT INTO model_contexts (site_id, name, category, content)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateContext :one
UPDATE model_contexts
SET site_id = $2,
    name = $3,
    category = $4,
    content = $5,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteContext :exec
DELETE FROM model_contexts
WHERE id = $1;

-- name: AttachContextToJob :exec
INSERT INTO job_contexts (job_id, context_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListContextsByJob :many
SELECT mc.*
FROM model_contexts mc
JOIN job_contexts jc ON jc.context_id = mc.id
WHERE jc.job_id = $1
ORDER BY mc.id ASC;
