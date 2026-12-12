-- name: CreateCluster :one
INSERT INTO clusters (job_id, name, intent, score)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetCluster :one
SELECT * FROM clusters
WHERE id = $1;

-- name: ListClustersByJob :many
SELECT * FROM clusters
WHERE job_id = $1
ORDER BY score DESC NULLS LAST, id ASC;

-- name: CreateArticle :one
INSERT INTO articles (job_id, cluster_id)
VALUES ($1, $2)
RETURNING *;

-- name: GetArticle :one
SELECT * FROM articles
WHERE id = $1;

-- name: ListArticlesByJob :many
SELECT * FROM articles
WHERE job_id = $1
ORDER BY id ASC;

-- name: UpdateArticleStatus :exec
UPDATE articles
SET status = $2,
    updated_at = now()
WHERE id = $1;

-- name: UpdateArticleBrief :exec
UPDATE articles
SET brief = $2,
    status = 'brief_ready',
    last_error = NULL,
    updated_at = now()
WHERE id = $1;

-- name: UpdateArticleContent :exec
UPDATE articles
SET title = $2,
    meta_title = $3,
    meta_description = $4,
    body = $5,
    embedding = $6,
    regen_feedback = NULL,
    status = 'generated',
    last_error = NULL,
    updated_at = now()
WHERE id = $1;

-- name: UpdateArticleQC :exec
UPDATE articles
SET qc_report = $2,
    status = $3,
    attempts = attempts + 1,
    last_error = $4,
    updated_at = now()
WHERE id = $1;

-- name: FailArticle :exec
UPDATE articles
SET status = 'failed',
    last_error = $2,
    updated_at = now()
WHERE id = $1;

-- name: CancelIncompleteArticlesByJob :exec
UPDATE articles
SET status = 'cancelled',
    updated_at = now()
WHERE job_id = $1
  AND status NOT IN ('checked', 'published', 'failed');

-- name: ResetArticlesForRetry :exec
UPDATE articles
SET status = CASE WHEN brief IS NOT NULL THEN 'brief_ready' ELSE 'pending' END,
    attempts = 0,
    last_error = NULL,
    updated_at = now()
WHERE job_id = $1
  AND status IN ('failed', 'cancelled');

-- name: QueueArticleRegeneration :one
UPDATE articles
SET status = CASE WHEN brief IS NOT NULL THEN 'brief_ready' ELSE 'pending' END,
    regen_feedback = $2,
    attempts = 0,
    last_error = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CreateArticleVersion :one
INSERT INTO article_versions (
    article_id,
    version_num,
    title,
    meta_title,
    meta_description,
    body,
    brief,
    qc_report,
    reason
)
VALUES (
    $1,
    COALESCE((SELECT MAX(version_num) FROM article_versions WHERE article_id = $1), 0) + 1,
    $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: ListArticleVersions :many
SELECT * FROM article_versions
WHERE article_id = $1
ORDER BY version_num DESC;

-- name: GetArticleVersion :one
SELECT * FROM article_versions
WHERE article_id = $1 AND version_num = $2;

-- name: RestoreArticleFromVersion :one
UPDATE articles
SET title = $2,
    meta_title = $3,
    meta_description = $4,
    body = $5,
    brief = $6,
    qc_report = $7,
    status = CASE WHEN $5::text IS NOT NULL AND $5::text <> '' THEN 'checked' ELSE 'brief_ready' END,
    last_error = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MinArticleDistanceForSite :one
SELECT COALESCE(MIN(a.embedding <=> $2), 1.0)::float8 AS min_distance
FROM articles a
JOIN jobs j ON j.id = a.job_id
WHERE j.site_id = $1
  AND a.embedding IS NOT NULL
  AND a.status IN ('generated', 'checked', 'published');
