-- name: GetJob :one
SELECT * FROM JOBS
WHERE id = $1;

-- name: UpsertSite :one
INSERT INTO sites (host, url)
VALUES ($1, $2)
    ON CONFLICT (host) DO UPDATE
    SET url = EXCLUDED.url
RETURNING id;

-- name: CreateJob :one
INSERT INTO jobs (site_id, articles_count, requirements)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ClaimJob :one
UPDATE jobs
SET locked_until = $1,
    updated_at = now()
WHERE id = (
    SELECT id FROM jobs
    WHERE status NOT IN ('done', 'failed')
      AND (locked_until IS NULL OR locked_until < now())
    ORDER BY created_at ASC
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: UpdateJobStatus :exec
UPDATE jobs
SET status = $2,
    locked_until = NULL,
    last_error = NULL,
    updated_at = now()
WHERE id = $1;

-- name: FailJobAttempt :exec
UPDATE jobs
SET attempts = attempts + 1,
    last_error = sqlc.arg(last_error)::text,
    locked_until = NULL,
    updated_at = now(),
    status = CASE
        WHEN attempts + 1 >= sqlc.arg(max_attempts)::int THEN 'failed'
        ELSE status
    END
WHERE id = $1;
