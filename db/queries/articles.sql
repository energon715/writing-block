-- name: CreateCluster :one
INSERT INTO clusters (job_id, name, intent, score)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: CreateArticle :one
INSERT INTO articles (job_id, cluster_id)
VALUES ($1, $2)
RETURNING *;

-- name: ListArticlesByJob :many
SELECT * FROM articles
WHERE job_id = $1
ORDER BY id ASC;

-- name: UpdateArticleStatus :exec
UPDATE articles
SET status = $2,
    updated_at = now()
WHERE id = $1;
