-- name: UpsertPage :one
INSERT INTO pages (site_id, url, status_code, title, h1, description, content, crawled_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (site_id, url) DO UPDATE
SET status_code = EXCLUDED.status_code,
    title = EXCLUDED.title,
    h1 = EXCLUDED.h1,
    description = EXCLUDED.description,
    content = EXCLUDED.content,
    crawled_at = now()
RETURNING *;

-- name: ListPagesBySite :many
SELECT * FROM pages
WHERE site_id = $1
ORDER BY id ASC;

-- name: UpdatePageEmbedding :exec
UPDATE pages
SET embedding = $2
WHERE id = $1;

-- name: MinPageDistanceForSite :one
SELECT COALESCE(MIN(embedding <=> $2), 1.0)::float8 AS min_distance
FROM pages
WHERE site_id = $1
  AND embedding IS NOT NULL;
