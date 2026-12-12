package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"writing-block/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ArticlesHandler struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewArticlesHandler(pool *pgxpool.Pool, queries *db.Queries) *ArticlesHandler {
	return &ArticlesHandler{pool: pool, queries: queries}
}

type ArticleSummaryResponse struct {
	ID              int64     `json:"id"`
	JobID           int64     `json:"job_id"`
	ClusterID       int64     `json:"cluster_id"`
	Status          string    `json:"status"`
	Title           *string   `json:"title,omitempty"`
	MetaTitle       *string   `json:"meta_title,omitempty"`
	MetaDescription *string   `json:"meta_description,omitempty"`
	Attempts        int32     `json:"attempts"`
	LastError       *string   `json:"last_error,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ArticleDetailResponse struct {
	ID              int64           `json:"id"`
	JobID           int64           `json:"job_id"`
	ClusterID       int64           `json:"cluster_id"`
	Status          string          `json:"status"`
	Title           *string         `json:"title,omitempty"`
	MetaTitle       *string         `json:"meta_title,omitempty"`
	MetaDescription *string         `json:"meta_description,omitempty"`
	Body            *string         `json:"body,omitempty"`
	Brief           json.RawMessage `json:"brief,omitempty"`
	QCReport        json.RawMessage `json:"qc_report,omitempty"`
	Attempts        int32           `json:"attempts"`
	LastError       *string         `json:"last_error,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type ArticleVersionResponse struct {
	ID              int64           `json:"id"`
	ArticleID       int64           `json:"article_id"`
	VersionNum      int32           `json:"version_num"`
	Title           *string         `json:"title,omitempty"`
	MetaTitle       *string         `json:"meta_title,omitempty"`
	MetaDescription *string         `json:"meta_description,omitempty"`
	Body            *string         `json:"body,omitempty"`
	Brief           json.RawMessage `json:"brief,omitempty"`
	QCReport        json.RawMessage `json:"qc_report,omitempty"`
	Reason          string          `json:"reason"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (h *ArticlesHandler) ListJournal(w http.ResponseWriter, r *http.Request) {
	limit := int32(25)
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
		searchFilter = pgtype.Text{String: q, Valid: true}
	}
	archiveMode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("archived")))
	switch archiveMode {
	case "all", "archived", "active":
	default:
		archiveMode = "all"
	}

	rows, err := h.queries.ListArticlesJournal(r.Context(), db.ListArticlesJournalParams{
		Status:      statusFilter,
		ArchiveMode: archiveMode,
		Search:      searchFilter,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list articles journal error")
		return
	}

	total, err := h.queries.CountArticlesJournal(r.Context(), db.CountArticlesJournalParams{
		Status:      statusFilter,
		ArchiveMode: archiveMode,
		Search:      searchFilter,
	})
	if err != nil {
		total = int32(len(rows))
	}

	items := make([]map[string]any, 0, len(rows))
	for _, a := range rows {
		items = append(items, map[string]any{
			"id":               a.ID,
			"job_id":           a.JobID,
			"cluster_id":       a.ClusterID,
			"site_host":        a.SiteHost,
			"cluster_name":     a.ClusterName,
			"status":           a.Status,
			"title":            textPtr(a.Title.String, a.Title.Valid),
			"meta_title":       textPtr(a.MetaTitle.String, a.MetaTitle.Valid),
			"meta_description": textPtr(a.MetaDescription.String, a.MetaDescription.Valid),
			"qc_report":        rawJSON(a.QcReport),
			"attempts":         a.Attempts,
			"last_error":       textPtr(a.LastError.String, a.LastError.Valid),
			"is_archived":      a.ArchivedAt.Valid || a.JobArchivedAt.Valid,
			"created_at":       a.CreatedAt.Time,
			"updated_at":       a.UpdatedAt.Time,
		})
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"articles": items,
		"total":    total,
		"limit":    limit,
		"offset":   offset,
	})
}

func (h *ArticlesHandler) ListByJob(w http.ResponseWriter, r *http.Request) {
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

	rows, err := h.queries.ListArticlesByJob(r.Context(), jobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list articles error")
		return
	}

	out := make([]ArticleSummaryResponse, 0, len(rows))
	for _, a := range rows {
		out = append(out, ArticleSummaryResponse{
			ID:              a.ID,
			JobID:           a.JobID,
			ClusterID:       a.ClusterID,
			Status:          a.Status,
			Title:           textPtr(a.Title.String, a.Title.Valid),
			MetaTitle:       textPtr(a.MetaTitle.String, a.MetaTitle.Valid),
			MetaDescription: textPtr(a.MetaDescription.String, a.MetaDescription.Valid),
			Attempts:        a.Attempts,
			LastError:       textPtr(a.LastError.String, a.LastError.Valid),
			CreatedAt:       a.CreatedAt.Time,
			UpdatedAt:       a.UpdatedAt.Time,
		})
	}

	RespondJSON(w, http.StatusOK, map[string]any{"articles": out})
}

func (h *ArticlesHandler) GetArticle(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}

	a, err := h.queries.GetArticle(r.Context(), articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	RespondJSON(w, http.StatusOK, toArticleDetail(a))
}

func (h *ArticlesHandler) ListVersions(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}

	if _, err := h.queries.GetArticle(r.Context(), articleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	rows, err := h.queries.ListArticleVersions(r.Context(), articleID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list article versions error")
		return
	}

	out := make([]ArticleVersionResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, ArticleVersionResponse{
			ID:              v.ID,
			ArticleID:       v.ArticleID,
			VersionNum:      v.VersionNum,
			Title:           textPtr(v.Title.String, v.Title.Valid),
			MetaTitle:       textPtr(v.MetaTitle.String, v.MetaTitle.Valid),
			MetaDescription: textPtr(v.MetaDescription.String, v.MetaDescription.Valid),
			Body:            textPtr(v.Body.String, v.Body.Valid),
			Brief:           rawJSON(v.Brief),
			QCReport:        rawJSON(v.QcReport),
			Reason:          v.Reason,
			CreatedAt:       v.CreatedAt.Time,
		})
	}
	RespondJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (h *ArticlesHandler) RestoreVersion(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}
	verNum, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || verNum <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid version number")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.queries.WithTx(tx)

	current, err := qtx.GetArticle(r.Context(), articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	target, err := qtx.GetArticleVersion(r.Context(), db.GetArticleVersionParams{
		ArticleID:  articleID,
		VersionNum: int32(verNum),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "version not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get version error")
		return
	}

	// Snapshot current state before restoring so nothing is ever lost.
	if current.Body.Valid && strings.TrimSpace(current.Body.String) != "" {
		_, _ = qtx.CreateArticleVersion(r.Context(), db.CreateArticleVersionParams{
			ArticleID:       current.ID,
			Title:           current.Title,
			MetaTitle:       current.MetaTitle,
			MetaDescription: current.MetaDescription,
			Body:            current.Body,
			Brief:           current.Brief,
			QcReport:        current.QcReport,
			Reason:          "before_restore",
		})
	}

	restored, err := qtx.RestoreArticleFromVersion(r.Context(), db.RestoreArticleFromVersionParams{
		ID:              articleID,
		Title:           target.Title,
		MetaTitle:       target.MetaTitle,
		MetaDescription: target.MetaDescription,
		Body:            target.Body,
		Brief:           target.Brief,
		QcReport:        target.QcReport,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "restore version error")
		return
	}

	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     current.JobID,
		ArticleID: pgtype.Int8{Int64: articleID, Valid: true},
		EventType: "article_restored",
		Message:   fmt.Sprintf("Статья #%d восстановлена из снапшота v%d", articleID, verNum),
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	RespondJSON(w, http.StatusOK, toArticleDetail(restored))
}

type RegenerateArticleRequest struct {
	Feedback string `json:"feedback"`
}

func (h *ArticlesHandler) Regenerate(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}

	var req RegenerateArticleRequest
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

	current, err := qtx.GetArticle(r.Context(), articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	// Preserve existing text as a snapshot before regenerating.
	if current.Body.Valid && strings.TrimSpace(current.Body.String) != "" {
		_, _ = qtx.CreateArticleVersion(r.Context(), db.CreateArticleVersionParams{
			ArticleID:       current.ID,
			Title:           current.Title,
			MetaTitle:       current.MetaTitle,
			MetaDescription: current.MetaDescription,
			Body:            current.Body,
			Brief:           current.Brief,
			QcReport:        current.QcReport,
			Reason:          "before_manual_regenerate",
		})
	}

	var fb pgtype.Text
	if t := strings.TrimSpace(req.Feedback); t != "" {
		fb = pgtype.Text{String: t, Valid: true}
	}

	updated, err := qtx.QueueArticleRegeneration(r.Context(), db.QueueArticleRegenerationParams{
		ID:            articleID,
		RegenFeedback: fb,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "queue regeneration error")
		return
	}

	if err := qtx.ResumeJobForGenerating(r.Context(), current.JobID); err != nil {
		RespondError(w, http.StatusInternalServerError, "resume job error")
		return
	}

	_, _ = qtx.CreateJobEvent(r.Context(), db.CreateJobEventParams{
		JobID:     current.JobID,
		ArticleID: pgtype.Int8{Int64: articleID, Valid: true},
		EventType: "article_regen_requested",
		Message:   fmt.Sprintf("Запрошена ручная перегенерация статьи #%d", articleID),
	})

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	RespondJSON(w, http.StatusAccepted, map[string]any{
		"id":     updated.ID,
		"job_id": updated.JobID,
		"status": updated.Status,
	})
}

func toArticleDetail(a db.Article) ArticleDetailResponse {
	return ArticleDetailResponse{
		ID:              a.ID,
		JobID:           a.JobID,
		ClusterID:       a.ClusterID,
		Status:          a.Status,
		Title:           textPtr(a.Title.String, a.Title.Valid),
		MetaTitle:       textPtr(a.MetaTitle.String, a.MetaTitle.Valid),
		MetaDescription: textPtr(a.MetaDescription.String, a.MetaDescription.Valid),
		Body:            textPtr(a.Body.String, a.Body.Valid),
		Brief:           rawJSON(a.Brief),
		QCReport:        rawJSON(a.QcReport),
		Attempts:        a.Attempts,
		LastError:       textPtr(a.LastError.String, a.LastError.Valid),
		CreatedAt:       a.CreatedAt.Time,
		UpdatedAt:       a.UpdatedAt.Time,
	}
}

func textPtr(s string, valid bool) *string {
	if !valid {
		return nil
	}
	v := s
	return &v
}

func rawJSON(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}
