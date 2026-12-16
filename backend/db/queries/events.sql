-- name: CreateJobEvent :one
INSERT INTO job_events (job_id, article_id, event_type, message, metadata)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListJobEvents :many
SELECT * FROM job_events
WHERE job_id = $1
ORDER BY id ASC;
