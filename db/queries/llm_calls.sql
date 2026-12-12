-- name: CreateLLMCall :one
INSERT INTO llm_calls (
    job_id,
    article_id,
    step,
    provider,
    model,
    prompt,
    response,
    prompt_tokens,
    completion_tokens,
    cost_usd,
    duration_ms,
    error
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetJobTotalCostUSD :one
SELECT COALESCE(SUM(cost_usd), 0)::float8 AS total_cost_usd
FROM llm_calls
WHERE job_id = $1;

-- name: GetDailyTotalCostUSD :one
SELECT COALESCE(SUM(cost_usd), 0)::float8 AS daily_cost_usd
FROM llm_calls
WHERE created_at >= now() - interval '24 hours';

-- name: ListLLMCallsByJob :many
SELECT * FROM llm_calls
WHERE job_id = $1
ORDER BY id ASC;

-- name: GetGlobalStats :one
SELECT
    (SELECT COUNT(*)::int FROM jobs) AS total_jobs,
    (SELECT COUNT(*)::int FROM jobs WHERE status NOT IN ('done', 'failed', 'cancelled')) AS active_jobs,
    (SELECT COUNT(*)::int FROM jobs WHERE status = 'done') AS done_jobs,
    (SELECT COUNT(*)::int FROM articles WHERE status IN ('checked', 'published')) AS completed_articles,
    (SELECT COALESCE(SUM(cost_usd), 0)::float8 FROM llm_calls) AS total_cost_usd,
    (SELECT COALESCE(SUM(cost_usd), 0)::float8 FROM llm_calls WHERE created_at >= now() - interval '24 hours') AS daily_cost_usd;
