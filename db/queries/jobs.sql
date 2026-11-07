-- name: GetJob :one
SELECT * FROM JOBS
WHERE id = $1;
