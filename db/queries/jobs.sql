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
