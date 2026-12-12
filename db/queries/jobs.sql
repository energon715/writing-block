-- name: GetJob :one
SELECT * FROM jobs
WHERE id = $1;

-- name: GetJobStatus :one
SELECT status FROM jobs
WHERE id = $1;

-- name: GetJobByIdempotencyKey :one
SELECT * FROM jobs
WHERE idempotency_key = $1;

-- name: CountActiveJobs :one
SELECT COUNT(*)::int AS active_count
FROM jobs
WHERE status NOT IN ('done', 'failed', 'cancelled');

-- name: HasActiveJobForSite :one
SELECT EXISTS(
    SELECT 1 FROM jobs
    WHERE site_id = $1
      AND status NOT IN ('done', 'failed', 'cancelled')
) AS has_active;

-- name: ListJobs :many
SELECT j.*, s.host AS site_host, s.url AS site_url,
       COALESCE((SELECT SUM(lc.cost_usd) FROM llm_calls lc WHERE lc.job_id = j.id), 0)::float8 AS total_cost_usd,
       (SELECT COUNT(*)::int FROM articles a WHERE a.job_id = j.id AND a.status IN ('checked', 'published')) AS completed_articles
FROM jobs j
JOIN sites s ON s.id = j.site_id
WHERE (sqlc.narg(status)::text IS NULL OR j.status = sqlc.narg(status)::text)
  AND (
      sqlc.arg(archive_mode)::text = 'all'
      OR (sqlc.arg(archive_mode)::text = 'archived' AND j.archived_at IS NOT NULL)
      OR (sqlc.arg(archive_mode)::text = 'active' AND j.archived_at IS NULL)
  )
  AND (
      sqlc.narg(search)::text IS NULL
      OR s.host ILIKE '%' || sqlc.narg(search)::text || '%'
      OR COALESCE(j.requirements, '') ILIKE '%' || sqlc.narg(search)::text || '%'
  )
ORDER BY j.created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountJobs :one
SELECT COUNT(*)::int AS total
FROM jobs j
JOIN sites s ON s.id = j.site_id
WHERE (sqlc.narg(status)::text IS NULL OR j.status = sqlc.narg(status)::text)
  AND (
      sqlc.arg(archive_mode)::text = 'all'
      OR (sqlc.arg(archive_mode)::text = 'archived' AND j.archived_at IS NOT NULL)
      OR (sqlc.arg(archive_mode)::text = 'active' AND j.archived_at IS NULL)
  )
  AND (
      sqlc.narg(search)::text IS NULL
      OR s.host ILIKE '%' || sqlc.narg(search)::text || '%'
      OR COALESCE(j.requirements, '') ILIKE '%' || sqlc.narg(search)::text || '%'
  );

-- name: ArchiveCompletedJobs :many
UPDATE jobs
SET archived_at = now(),
    updated_at = now()
WHERE archived_at IS NULL
  AND status IN ('done', 'failed', 'cancelled')
RETURNING id;

-- name: ArchiveJob :one
UPDATE jobs
SET archived_at = now(),
    updated_at = now()
WHERE id = $1
  AND status IN ('done', 'failed', 'cancelled')
RETURNING *;

-- name: UnarchiveJob :one
UPDATE jobs
SET archived_at = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteFinishedJob :execrows
DELETE FROM jobs
WHERE id = $1
  AND status IN ('done', 'failed', 'cancelled');

-- name: UpsertSite :one
INSERT INTO sites (host, url)
VALUES ($1, $2)
    ON CONFLICT (host) DO UPDATE
    SET url = EXCLUDED.url
RETURNING id;

-- name: GetSite :one
SELECT * FROM sites
WHERE id = $1;

-- name: MarkSiteCrawled :exec
UPDATE sites
SET crawled_at = now()
WHERE id = $1;

-- name: CreateJob :one
INSERT INTO jobs (
    site_id,
    articles_count,
    requirements,
    start_after,
    require_approval,
    custom_seeds,
    preset_id,
    llm_config,
    idempotency_key
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ClaimJob :one
UPDATE jobs
SET locked_until = $1,
    updated_at = now()
WHERE id = (
    SELECT id FROM jobs
    WHERE status NOT IN ('done', 'failed', 'cancelled', 'awaiting_approval')
      AND start_after <= now()
      AND (locked_until IS NULL OR locked_until < now())
    ORDER BY created_at ASC
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: UpdateJobStatus :exec
UPDATE jobs
SET status = $2,
    attempts = 0,
    locked_until = NULL,
    last_error = NULL,
    updated_at = now()
WHERE id = $1
  AND status <> 'cancelled';

-- name: ExtendJobLock :exec
UPDATE jobs
SET locked_until = $2,
    updated_at = now()
WHERE id = $1;

-- name: ReleaseJobLock :exec
UPDATE jobs
SET locked_until = NULL,
    updated_at = now()
WHERE id = $1;

-- name: CancelJob :one
UPDATE jobs
SET status = 'cancelled',
    cancelled_at = now(),
    locked_until = NULL,
    updated_at = now()
WHERE id = $1
  AND status NOT IN ('done', 'failed', 'cancelled')
RETURNING *;

-- name: RetryJob :one
UPDATE jobs
SET status = $2,
    attempts = 0,
    last_error = NULL,
    cancelled_at = NULL,
    locked_until = NULL,
    start_after = now(),
    updated_at = now()
WHERE id = $1
  AND status IN ('failed', 'cancelled')
RETURNING *;

-- name: ApproveJob :one
UPDATE jobs
SET status = 'generating',
    locked_until = NULL,
    updated_at = now()
WHERE id = $1
  AND status = 'awaiting_approval'
RETURNING *;

-- name: ResumeJobForGenerating :exec
UPDATE jobs
SET status = 'generating',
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
WHERE id = $1
  AND status <> 'cancelled';

-- name: FailJobImmediately :exec
UPDATE jobs
SET status = 'failed',
    last_error = $2,
    locked_until = NULL,
    updated_at = now()
WHERE id = $1
  AND status <> 'cancelled';
