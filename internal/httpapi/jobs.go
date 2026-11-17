package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"writing-block/internal/db"
	"writing-block/internal/urlnorm"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type JobsHandler struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewJobsHandler(pool *pgxpool.Pool, queries *db.Queries) *JobsHandler {
	return &JobsHandler{
		pool:    pool,
		queries: queries,
	}
}

type CreateJobRequest struct {
	URL           string  `json:"url"`
	ArticlesCount int     `json:"articles_count"`
	Requirements  *string `json:"requirements"`
}

type CreateJobResponse struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

type JobResponse struct {
	ID            int64     `json:"id"`
	SiteID        int64     `json:"site_id"`
	Status        string    `json:"status"`
	ArticlesCount int64     `json:"articles_count"`
	Requirements  *string   `json:"requirements,omitempty"`
	LastError     *string   `json:"last_error,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

func (h *JobsHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var req CreateJobRequest

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ArticlesCount > 20 || req.ArticlesCount < 1 {
		RespondError(w, http.StatusBadRequest, "must be between 1 and 20")
		return
	}

	result, err := urlnorm.Normalize(r.Context(), req.URL)
	if err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())

	qtx := h.queries.WithTx(tx)

	siteID, err := qtx.UpsertSite(r.Context(), db.UpsertSiteParams{
		Host: result.Host,
		Url:  result.URL,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "upsert error")
		return
	}

	var reqText pgtype.Text
	if req.Requirements != nil {
		reqText = pgtype.Text{String: *req.Requirements, Valid: true}
	}

	job, err := qtx.CreateJob(r.Context(), db.CreateJobParams{
		SiteID:        siteID,
		ArticlesCount: int32(req.ArticlesCount),
		Requirements:  reqText,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "Create job error")
		return
	}

	err = tx.Commit(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	RespondJSON(w, http.StatusAccepted, CreateJobResponse{
		ID:     job.ID,
		Status: job.Status,
	})

}

func (h *JobsHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	jobID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || jobID <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid job id")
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

	var requirements *string
	if jobInfo.Requirements.Valid {
		requirements = &jobInfo.Requirements.String
	}

	var lastError *string
	if jobInfo.LastError.Valid {
		lastError = &jobInfo.LastError.String
	}

	RespondJSON(w, http.StatusOK, JobResponse{
		ID:            jobInfo.ID,
		SiteID:        jobInfo.SiteID,
		Status:        jobInfo.Status,
		CreatedAt:     jobInfo.CreatedAt.Time,
		ArticlesCount: int64(jobInfo.ArticlesCount),
		Requirements:  requirements,
		LastError:     lastError,
	})
}
