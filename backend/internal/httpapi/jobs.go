package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/db"
	"unblo-service/internal/urlnorm"
	"unblo-service/internal/worker"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type JobsHandler struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	cfg     *config.Config
}

func NewJobsHandler(pool *pgxpool.Pool, queries *db.Queries, cfg *config.Config) *JobsHandler {
	return &JobsHandler{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
	}
}

type CreateJobRequest struct {
	URL             string                 `json:"url"`
	ArticlesCount   int                    `json:"articles_count"`
	Requirements    *string                `json:"requirements"`
	PresetID        *int64                 `json:"preset_id"`
	ContextIDs      []int64                `json:"context_ids"`
	LLMOverride     *worker.JobLLMOverride `json:"llm_override"`
	RequireApproval bool                   `json:"require_approval"`
	CustomSeeds     []string               `json:"custom_seeds"`
	DelaySeconds    int                    `json:"delay_seconds"` // optional 0..30s Undo window before worker picks up
}

type CreateJobResponse struct {
	ID               int64     `json:"id"`
	Status           string    `json:"status"`
	EstimatedCostUSD float64   `json:"estimated_cost_usd"`
	StartAfter       time.Time `json:"start_after"`
	Deduplicated     bool      `json:"deduplicated,omitempty"`
}

type JobResponse struct {
	ID              int64           `json:"id"`
	SiteID          int64           `json:"site_id"`
	Status          string          `json:"status"`
	ArticlesCount   int64           `json:"articles_count"`
	Requirements    *string         `json:"requirements,omitempty"`
	LastError       *string         `json:"last_error,omitempty"`
	TotalCostUSD    float64         `json:"total_cost_usd"`
	RequireApproval bool            `json:"require_approval"`
	PresetID        *int64          `json:"preset_id,omitempty"`
	LLMConfig       json.RawMessage `json:"llm_config,omitempty"`
	CustomSeeds     json.RawMessage `json:"custom_seeds,omitempty"`
	ContextIDs      []int64         `json:"context_ids,omitempty"`
	StartAfter      time.Time       `json:"start_after"`
	CancelledAt     *time.Time      `json:"cancelled_at,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

func (h *JobsHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	// 1. Idempotency-Key check: double-click returns the same job safely.
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey != "" {
		existing, err := h.queries.GetJobByIdempotencyKey(r.Context(), pgtype.Text{String: idemKey, Valid: true})
		if err == nil {
			RespondJSON(w, http.StatusAccepted, CreateJobResponse{
				ID:               existing.ID,
				Status:           existing.Status,
				EstimatedCostUSD: h.estimateExistingJobCost(existing),
				StartAfter:       existing.StartAfter.Time,
				Deduplicated:     true,
			})
			return
		} else if !errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusInternalServerError, "idempotency check error")
			return
		}
	}

	var req CreateJobRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ArticlesCount > 20 || req.ArticlesCount < 1 {
		RespondError(w, http.StatusBadRequest, "articles_count must be between 1 and 20")
		return
	}
	if req.DelaySeconds < 0 || req.DelaySeconds > 30 {
		RespondError(w, http.StatusBadRequest, "delay_seconds must be between 0 and 30")
		return
	}
	if req.LLMOverride != nil && req.LLMOverride.Provider != "" {
		switch strings.ToLower(strings.TrimSpace(req.LLMOverride.Provider)) {
		case "ollama", "openai", "codex_cli", "mock":
		default:
			RespondError(w, http.StatusBadRequest, "llm_override.provider must be one of: ollama, openai, codex_cli, mock")
			return
		}
	}

	result, err := urlnorm.Normalize(r.Context(), req.URL)
	if err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	var llmConfigBytes []byte
	if req.LLMOverride != nil {
		llmConfigBytes, _ = json.Marshal(req.LLMOverride)
	}

	var customSeedsBytes []byte
	if len(req.CustomSeeds) > 0 {
		cleaned := make([]string, 0, len(req.CustomSeeds))
		for _, s := range req.CustomSeeds {
			if t := strings.TrimSpace(s); t != "" {
				cleaned = append(cleaned, t)
			}
		}
		if len(cleaned) > 30 {
			RespondError(w, http.StatusBadRequest, "custom_seeds supports at most 30 phrases")
			return
		}
		if len(cleaned) > 0 {
			customSeedsBytes, _ = json.Marshal(cleaned)
		}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())

	// Serialize global queue-capacity and per-site active-job checks to avoid TOCTOU races.
	if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(8842101)"); err != nil {
		RespondError(w, http.StatusInternalServerError, "database lock error")
		return
	}

	qtx := h.queries.WithTx(tx)

	// Re-check Idempotency-Key inside the serialized transaction so concurrent
	// retries with the same key cleanly return the created job instead of 409/429/500.
	if idemKey != "" {
		if existing, err := qtx.GetJobByIdempotencyKey(r.Context(), pgtype.Text{String: idemKey, Valid: true}); err == nil {
			RespondJSON(w, http.StatusAccepted, CreateJobResponse{
				ID:               existing.ID,
				Status:           existing.Status,
				EstimatedCostUSD: h.estimateExistingJobCost(existing),
				StartAfter:       existing.StartAfter.Time,
				Deduplicated:     true,
			})
			return
		}
	}

	// Global queue protection (checked atomically under the transaction advisory lock).
	if h.cfg.Security.MaxActiveJobs > 0 {
		activeCount, err := qtx.CountActiveJobs(r.Context())
		if err != nil {
			RespondError(w, http.StatusInternalServerError, "count active jobs error")
			return
		}
		if int(activeCount) >= h.cfg.Security.MaxActiveJobs {
			RespondError(w, http.StatusTooManyRequests, "queue is full: too many active jobs")
			return
		}
	}

	siteID, err := qtx.UpsertSite(r.Context(), db.UpsertSiteParams{
		Host: result.Host,
		Url:  result.URL,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "upsert site error")
		return
	}

	// Prevent concurrent duplicate active jobs for the same site.
	hasActive, err := qtx.HasActiveJobForSite(r.Context(), siteID)
	if err == nil && hasActive {
		RespondError(w, http.StatusConflict, "an active job for this site is already running; wait or cancel it first")
		return
	}

	var presetID pgtype.Int8
	if req.PresetID != nil && *req.PresetID > 0 {
		if _, err := qtx.GetPreset(r.Context(), *req.PresetID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				RespondError(w, http.StatusBadRequest, "preset_id not found")
				return
			}
			RespondError(w, http.StatusInternalServerError, "preset lookup error")
			return
		}
		presetID = pgtype.Int8{Int64: *req.PresetID, Valid: true}
	}

	var reqText pgtype.Text
	if req.Requirements != nil {
		cleanReq := strings.TrimSpace(strings.ReplaceAll(*req.Requirements, "\x00", ""))
		if cleanReq != "" {
			reqText = pgtype.Text{String: cleanReq, Valid: true}
		}
	}

	var idemParam pgtype.Text
	if idemKey != "" {
		idemParam = pgtype.Text{String: idemKey, Valid: true}
	}

	delay := h.cfg.Security.DefaultUndoDelay
	if req.DelaySeconds > 0 {
		delay = time.Duration(req.DelaySeconds) * time.Second
	}
	startAfter := time.Now().Add(delay)

	job, err := qtx.CreateJob(r.Context(), db.CreateJobParams{
		SiteID:          siteID,
		ArticlesCount:   int32(req.ArticlesCount),
		Requirements:    reqText,
		StartAfter:      pgtype.Timestamptz{Time: startAfter, Valid: true},
		RequireApproval: req.RequireApproval,
		CustomSeeds:     customSeedsBytes,
		PresetID:        presetID,
		LlmConfig:       llmConfigBytes,
		IdempotencyKey:  idemParam,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "create job error")
		return
	}

	for _, cid := range req.ContextIDs {
		if cid <= 0 {
			continue
		}
		if _, err := qtx.GetContext(r.Context(), cid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				RespondError(w, http.StatusBadRequest, fmt.Sprintf("context_id %d not found", cid))
				return
			}
			RespondError(w, http.StatusInternalServerError, "context lookup error")
			return
		}
		if err := qtx.AttachContextToJob(r.Context(), db.AttachContextToJobParams{
			JobID:     job.ID,
			ContextID: cid,
		}); err != nil {
			RespondError(w, http.StatusInternalServerError, "attach context error")
			return
		}
	}

	metaBytes, _ := json.Marshal(map[string]any{
		"url":              result.URL,
		"articles_count":   req.ArticlesCount,
		"preset_id":        req.PresetID,
		"context_ids":      req.ContextIDs,
		"require_approval": req.RequireApproval,
		"delay_seconds":    int(delay.Seconds()),
	})
	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     job.ID,
		EventType: "job_created",
		Message:   "Задание создано для " + result.Host,
		Metadata:  metaBytes,
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	RespondJSON(w, http.StatusAccepted, CreateJobResponse{
		ID:               job.ID,
		Status:           job.Status,
		EstimatedCostUSD: h.estimateExistingJobCost(job),
		StartAfter:       job.StartAfter.Time,
	})
}

func (h *JobsHandler) estimateExistingJobCost(job db.Job) float64 {
	provider := strings.ToLower(strings.TrimSpace(h.cfg.LLM.Provider))
	model := strings.ToLower(strings.TrimSpace(h.cfg.LLM.OpenAIModel))
	if len(job.LlmConfig) > 0 {
		var ov worker.JobLLMOverride
		if json.Unmarshal(job.LlmConfig, &ov) == nil {
			if p := strings.ToLower(strings.TrimSpace(ov.Provider)); p != "" {
				provider = p
			}
			if m := strings.ToLower(strings.TrimSpace(ov.Model)); m != "" {
				model = m
			}
		}
	}
	if provider == "ollama" || provider == "mock" || (provider == "openai" && strings.HasSuffix(model, ":free")) {
		return 0
	}
	return math.Round(float64(job.ArticlesCount)*h.cfg.LLM.EstimatedCostPerArticle*10000) / 10000
}

func (h *JobsHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	limit := int32(20)
	offset := int32(0)
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 100 {
		limit = int32(v)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v >= 0 {
		offset = int32(v)
	}
	var statusFilter pgtype.Text
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		statusFilter = pgtype.Text{String: st, Valid: true}
	}
	var searchFilter pgtype.Text
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		searchFilter = pgtype.Text{String: escapeLike(q), Valid: true}
	}
	archiveMode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("archived")))
	switch archiveMode {
	case "all", "archived", "active":
	default:
		archiveMode = "active"
	}

	rows, err := h.queries.ListJobs(r.Context(), db.ListJobsParams{
		Status:      statusFilter,
		ArchiveMode: archiveMode,
		Search:      searchFilter,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list jobs error")
		return
	}

	total, err := h.queries.CountJobs(r.Context(), db.CountJobsParams{
		Status:      statusFilter,
		ArchiveMode: archiveMode,
		Search:      searchFilter,
	})
	if err != nil {
		total = int32(len(rows))
	}

	items := make([]map[string]any, 0, len(rows))
	for _, j := range rows {
		var archivedAt *time.Time
		if j.ArchivedAt.Valid {
			t := j.ArchivedAt.Time
			archivedAt = &t
		}
		items = append(items, map[string]any{
			"id":                 j.ID,
			"site_id":            j.SiteID,
			"site_host":          j.SiteHost,
			"site_url":           j.SiteUrl,
			"status":             j.Status,
			"articles_count":     j.ArticlesCount,
			"completed_articles": j.CompletedArticles,
			"require_approval":   j.RequireApproval,
			"preset_id":          int8Ptr(j.PresetID),
			"total_cost_usd":     math.Round(j.TotalCostUsd*1000000) / 1000000,
			"last_error":         textPtr(j.LastError.String, j.LastError.Valid),
			"archived_at":        archivedAt,
			"created_at":         j.CreatedAt.Time,
			"updated_at":         j.UpdatedAt.Time,
		})
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"jobs":   items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *JobsHandler) ArchiveCompletedJobs(w http.ResponseWriter, r *http.Request) {
	ids, err := h.queries.ArchiveCompletedJobs(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "archive completed jobs error")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{
		"archived_count": len(ids),
		"archived_ids":   ids,
	})
}

func (h *JobsHandler) ArchiveJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	j, err := h.queries.ArchiveJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusConflict, "only finished or cancelled jobs can be archived")
			return
		}
		RespondError(w, http.StatusInternalServerError, "archive job error")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{
		"id":          j.ID,
		"archived_at": j.ArchivedAt.Time,
	})
}

func (h *JobsHandler) UnarchiveJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	j, err := h.queries.UnarchiveJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "unarchive job error")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{
		"id":          j.ID,
		"archived_at": nil,
	})
}

func (h *JobsHandler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	rows, err := h.queries.DeleteFinishedJob(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "delete job error")
		return
	}
	if rows == 0 {
		RespondError(w, http.StatusConflict, "job not found or still active; cancel it before deleting")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *JobsHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}

	jobInfo, err := h.queries.GetJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job info error")
		return
	}

	totalCost, err := h.queries.GetJobTotalCostUSD(r.Context(), jobID)
	if err != nil {
		totalCost = 0
	}

	ctxs, _ := h.queries.ListContextsByJob(r.Context(), jobID)
	ctxIDs := make([]int64, 0, len(ctxs))
	for _, c := range ctxs {
		ctxIDs = append(ctxIDs, c.ID)
	}

	var cancelledAt *time.Time
	if jobInfo.CancelledAt.Valid {
		t := jobInfo.CancelledAt.Time
		cancelledAt = &t
	}

	RespondJSON(w, http.StatusOK, JobResponse{
		ID:              jobInfo.ID,
		SiteID:          jobInfo.SiteID,
		Status:          jobInfo.Status,
		ArticlesCount:   int64(jobInfo.ArticlesCount),
		Requirements:    textPtr(jobInfo.Requirements.String, jobInfo.Requirements.Valid),
		LastError:       textPtr(jobInfo.LastError.String, jobInfo.LastError.Valid),
		TotalCostUSD:    math.Round(totalCost*1000000) / 1000000,
		RequireApproval: jobInfo.RequireApproval,
		PresetID:        int8Ptr(jobInfo.PresetID),
		LLMConfig:       rawJSON(jobInfo.LlmConfig),
		CustomSeeds:     rawJSON(jobInfo.CustomSeeds),
		ContextIDs:      ctxIDs,
		StartAfter:      jobInfo.StartAfter.Time,
		CancelledAt:     cancelledAt,
		CreatedAt:       jobInfo.CreatedAt.Time,
		UpdatedAt:       jobInfo.UpdatedAt.Time,
	})
}

func (h *JobsHandler) CancelJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.queries.WithTx(tx)

	cancelled, err := qtx.CancelJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusConflict, "job not found or already finished/cancelled")
			return
		}
		RespondError(w, http.StatusInternalServerError, "cancel job error")
		return
	}

	_ = qtx.CancelIncompleteArticlesByJob(r.Context(), jobID)
	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     jobID,
		EventType: "job_cancelled",
		Message:   "Генерация отменена пользователем",
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"id":           cancelled.ID,
		"status":       cancelled.Status,
		"cancelled_at": cancelled.CancelledAt.Time,
	})
}

func (h *JobsHandler) RetryJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(8842101)"); err != nil {
		RespondError(w, http.StatusInternalServerError, "database lock error")
		return
	}
	qtx := h.queries.WithTx(tx)

	current, err := qtx.GetJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}
	if current.Status != "failed" && current.Status != "cancelled" {
		RespondError(w, http.StatusConflict, "only failed or cancelled jobs can be retried")
		return
	}

	hasActive, err := qtx.HasActiveJobForSite(r.Context(), current.SiteID)
	if err == nil && hasActive {
		RespondError(w, http.StatusConflict, "an active job for this site is already running; wait or cancel it first")
		return
	}
	if h.cfg.Security.MaxActiveJobs > 0 {
		activeCount, err := qtx.CountActiveJobs(r.Context())
		if err == nil && int(activeCount) >= h.cfg.Security.MaxActiveJobs {
			RespondError(w, http.StatusTooManyRequests, "queue is full: too many active jobs")
			return
		}
	}

	// Resume from the farthest already-saved checkpoint without bypassing require_approval.
	resumeStatus := "pending"
	if arts, err := qtx.ListArticlesByJob(r.Context(), jobID); err == nil && len(arts) > 0 {
		approved := !current.RequireApproval
		if !approved {
			for _, a := range arts {
				if a.Status == "brief_ready" || a.Status == "generated" || a.Status == "checked" || a.Status == "published" {
					approved = true
					break
				}
			}
			if !approved {
				if events, err := qtx.ListJobEvents(r.Context(), jobID); err == nil {
					for _, ev := range events {
						if ev.EventType == "job_approved" {
							approved = true
							break
						}
					}
				}
			}
		}
		if approved {
			resumeStatus = "generating"
		} else {
			resumeStatus = "awaiting_approval"
		}
		_ = qtx.ResetArticlesForRetry(r.Context(), jobID)
	} else if kws, err := qtx.ListKeywordsByJob(r.Context(), jobID); err == nil && len(kws) > 0 {
		resumeStatus = "planning"
	}

	retried, err := qtx.RetryJob(r.Context(), db.RetryJobParams{
		ID:     jobID,
		Status: resumeStatus,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusConflict, "only failed or cancelled jobs can be retried")
			return
		}
		RespondError(w, http.StatusInternalServerError, "retry job error")
		return
	}

	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     jobID,
		EventType: "job_retried",
		Message:   "Задание перезапущено со стадии " + resumeStatus,
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"id":     retried.ID,
		"status": retried.Status,
	})
}

type ApproveJobRequest struct {
	// Optional subset of article IDs to generate; omitted/empty approves all planned articles.
	ArticleIDs []int64 `json:"article_ids"`
}

func (h *JobsHandler) ApproveJob(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}

	var req ApproveJobRequest
	if r.Body != nil && r.ContentLength != 0 {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req)
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.queries.WithTx(tx)

	approved, err := qtx.ApproveJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusConflict, "job is not awaiting approval")
			return
		}
		RespondError(w, http.StatusInternalServerError, "approve job error")
		return
	}

	if len(req.ArticleIDs) > 0 {
		arts, err := qtx.ListArticlesByJob(r.Context(), jobID)
		if err != nil {
			RespondError(w, http.StatusInternalServerError, "list articles error")
			return
		}
		existing := make(map[int64]bool, len(arts))
		for _, a := range arts {
			existing[a.ID] = true
		}
		keep := make(map[int64]bool, len(req.ArticleIDs))
		for _, id := range req.ArticleIDs {
			if !existing[id] {
				RespondError(w, http.StatusBadRequest, fmt.Sprintf("article_id %d does not belong to job %d", id, jobID))
				return
			}
			keep[id] = true
		}
		for _, a := range arts {
			if !keep[a.ID] {
				_ = qtx.UpdateArticleStatus(r.Context(), db.UpdateArticleStatusParams{
					ID:     a.ID,
					Status: "cancelled",
				})
			}
		}
	}

	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     jobID,
		EventType: "job_approved",
		Message:   "Темы подтверждены пользователем, запущена генерация",
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"id":     approved.ID,
		"status": approved.Status,
	})
}

func (h *JobsHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	if _, err := h.queries.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	rows, err := h.queries.ListJobEvents(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list events error")
		return
	}

	events := make([]map[string]any, 0, len(rows))
	for _, ev := range rows {
		events = append(events, map[string]any{
			"id":         ev.ID,
			"job_id":     ev.JobID,
			"article_id": int8Ptr(ev.ArticleID),
			"event_type": ev.EventType,
			"message":    ev.Message,
			"metadata":   rawJSON(ev.Metadata),
			"created_at": ev.CreatedAt.Time,
		})
	}
	RespondJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (h *JobsHandler) ListKeywords(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	if _, err := h.queries.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	kws, err := h.queries.ListKeywordsByJob(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list keywords error")
		return
	}
	clusters, _ := h.queries.ListClustersByJob(r.Context(), jobID)

	kwOut := make([]map[string]any, 0, len(kws))
	for _, k := range kws {
		kwOut = append(kwOut, map[string]any{
			"id":          k.ID,
			"cluster_id":  int8Ptr(k.ClusterID),
			"phrase":      k.Phrase,
			"shows":       k.Shows,
			"freq_group":  textPtr(k.FreqGroup.String, k.FreqGroup.Valid),
			"score":       k.Score.Float32,
			"is_main":     k.IsMain,
			"is_excluded": k.IsExcluded,
		})
	}

	clOut := make([]map[string]any, 0, len(clusters))
	for _, c := range clusters {
		clOut = append(clOut, map[string]any{
			"id":     c.ID,
			"name":   c.Name,
			"intent": textPtr(c.Intent.String, c.Intent.Valid),
			"score":  c.Score.Float32,
		})
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"clusters": clOut,
		"keywords": kwOut,
	})
}

func (h *JobsHandler) ListLLMCalls(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	if _, err := h.queries.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	includePrompts := r.URL.Query().Get("include_prompts") == "true"
	rows, err := h.queries.ListLLMCallsByJob(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list llm calls error")
		return
	}

	out := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		var cost float64
		if f, err := c.CostUsd.Float64Value(); err == nil && f.Valid {
			cost = f.Float64
		}
		item := map[string]any{
			"id":                c.ID,
			"article_id":        int8Ptr(c.ArticleID),
			"step":              c.Step,
			"provider":          c.Provider,
			"model":             c.Model,
			"prompt_tokens":     c.PromptTokens.Int32,
			"completion_tokens": c.CompletionTokens.Int32,
			"cost_usd":          cost,
			"duration_ms":       c.DurationMs.Int32,
			"error":             textPtr(c.Error.String, c.Error.Valid),
			"created_at":        c.CreatedAt.Time,
		}
		if includePrompts {
			item["prompt"] = c.Prompt
			item["response"] = textPtr(c.Response.String, c.Response.Valid)
		}
		out = append(out, item)
	}

	RespondJSON(w, http.StatusOK, map[string]any{"llm_calls": out})
}

func (h *JobsHandler) ExportZIP(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	if _, err := h.queries.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	arts, err := h.queries.ListArticlesByJob(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list articles error")
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifest := make([]map[string]any, 0, len(arts))
	for i, a := range arts {
		filename := fmt.Sprintf("article_%02d_%d.md", i+1, a.ID)
		manifest = append(manifest, map[string]any{
			"id":               a.ID,
			"file":             filename,
			"status":           a.Status,
			"title":            a.Title.String,
			"meta_title":       a.MetaTitle.String,
			"meta_description": a.MetaDescription.String,
		})
		if !a.Body.Valid || strings.TrimSpace(a.Body.String) == "" {
			continue
		}
		fw, err := zw.Create(filename)
		if err != nil {
			continue
		}
		frontmatter := fmt.Sprintf("---\ntitle: %q\nmeta_title: %q\nmeta_description: %q\nstatus: %q\n---\n\n",
			a.Title.String, a.MetaTitle.String, a.MetaDescription.String, a.Status)
		_, _ = fw.Write([]byte(frontmatter + a.Body.String))
	}

	if mw, err := zw.Create("manifest.json"); err == nil {
		b, _ := json.MarshalIndent(manifest, "", "  ")
		_, _ = mw.Write(b)
	}
	_ = zw.Close()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"job_%d_articles.zip\"", jobID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// StreamProgress sends live Server-Sent Events (SSE) updates for a job until completion or client disconnect.
func (h *JobsHandler) StreamProgress(w http.ResponseWriter, r *http.Request) {
	jobID, ok := parseIDParam(w, r, "id", "job")
	if !ok {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		RespondError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	if _, err := h.queries.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	// Disable server write timeout for this long-lived SSE stream.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sendSnapshot := func() (string, error) {
		job, err := h.queries.GetJob(r.Context(), jobID)
		if err != nil {
			return "", err
		}
		cost, _ := h.queries.GetJobTotalCostUSD(r.Context(), jobID)
		arts, _ := h.queries.ListArticlesByJob(r.Context(), jobID)
		events, _ := h.queries.ListJobEvents(r.Context(), jobID)

		artSummaries := make([]map[string]any, 0, len(arts))
		for _, a := range arts {
			artSummaries = append(artSummaries, map[string]any{
				"id":     a.ID,
				"status": a.Status,
				"title":  textPtr(a.Title.String, a.Title.Valid),
			})
		}

		var lastEvent map[string]any
		if len(events) > 0 {
			ev := events[len(events)-1]
			lastEvent = map[string]any{
				"id":         ev.ID,
				"event_type": ev.EventType,
				"message":    ev.Message,
				"created_at": ev.CreatedAt.Time,
			}
		}

		payload, _ := json.Marshal(map[string]any{
			"id":             job.ID,
			"status":         job.Status,
			"total_cost_usd": math.Round(cost*1000000) / 1000000,
			"last_error":     textPtr(job.LastError.String, job.LastError.Valid),
			"articles":       artSummaries,
			"last_event":     lastEvent,
		})
		fmt.Fprintf(w, "event: progress\ndata: %s\n\n", payload)
		flusher.Flush()
		return job.Status, nil
	}

	status, err := sendSnapshot()
	if err != nil || isTerminalJobStatus(status) {
		return
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			status, err := sendSnapshot()
			if err != nil || isTerminalJobStatus(status) {
				return
			}
		}
	}
}

func isTerminalJobStatus(s string) bool {
	return s == "done" || s == "failed" || s == "cancelled"
}

func parseIDParam(w http.ResponseWriter, r *http.Request, param, label string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, param), 10, 64)
	if err != nil || id <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid "+label+" id")
		return 0, false
	}
	return id, true
}

func int8Ptr(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}
