package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/db"
	"unblo-service/internal/llm"
	"unblo-service/internal/publisher"
	"unblo-service/internal/qc"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

type ArticlesHandler struct {
	pool     *pgxpool.Pool
	queries  *db.Queries
	qcCfg    config.QCConfig
	pub      publisher.Publisher
	embedder llm.Embedder
}

func NewArticlesHandler(pool *pgxpool.Pool, queries *db.Queries) *ArticlesHandler {
	return &ArticlesHandler{pool: pool, queries: queries}
}

func (h *ArticlesHandler) WithQCConfig(cfg config.QCConfig) *ArticlesHandler {
	h.qcCfg = cfg
	return h
}

func (h *ArticlesHandler) WithPublisher(pub publisher.Publisher) *ArticlesHandler {
	h.pub = pub
	return h
}

func (h *ArticlesHandler) WithEmbedder(emb llm.Embedder) *ArticlesHandler {
	h.embedder = emb
	return h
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
		searchFilter = pgtype.Text{String: escapeLike(q), Valid: true}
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

	parentJob, err := qtx.GetJob(r.Context(), current.JobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}
	if parentJob.Status != "done" && parentJob.Status != "failed" && parentJob.Status != "cancelled" {
		RespondError(w, http.StatusConflict, fmt.Sprintf("cannot regenerate article while parent job is in status %q", parentJob.Status))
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

// GetWritingContext returns everything an external AI agent (Gemini/Claude/Cursor via MCP)
// needs to author an SEO article directly: site facts, Wordstat cluster keywords,
// brand contexts, editorial requirements, and QC thresholds.
func (h *ArticlesHandler) GetWritingContext(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}

	ctx := r.Context()
	art, err := h.queries.GetArticle(ctx, articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	job, err := h.queries.GetJob(ctx, art.JobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	site, err := h.queries.GetSite(ctx, job.SiteID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get site error")
		return
	}

	cluster, err := h.queries.GetCluster(ctx, art.ClusterID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get cluster error")
		return
	}

	kwRows, _ := h.queries.ListKeywordsByCluster(ctx, pgtype.Int8{Int64: art.ClusterID, Valid: true})
	mainKeyword := cluster.Name
	keywordsOut := make([]map[string]any, 0, len(kwRows))
	for _, k := range kwRows {
		if k.IsMain {
			mainKeyword = k.Phrase
		}
		keywordsOut = append(keywordsOut, map[string]any{
			"phrase":     k.Phrase,
			"shows":      k.Shows,
			"freq_group": k.FreqGroup.String,
			"score":      k.Score.Float32,
			"is_main":    k.IsMain,
		})
	}

	pageRows, _ := h.queries.ListPagesBySite(ctx, job.SiteID)
	pagesOut := make([]map[string]any, 0, min(len(pageRows), 8))
	for i, p := range pageRows {
		if i >= 8 {
			break
		}
		snippet := strings.TrimSpace(p.Content.String)
		if runes := []rune(snippet); len(runes) > 600 {
			snippet = string(runes[:600]) + "…"
		}
		pagesOut = append(pagesOut, map[string]any{
			"url":         p.Url,
			"title":       p.Title.String,
			"h1":          p.H1.String,
			"description": p.Description.String,
			"snippet":     snippet,
		})
	}

	ctxRows, _ := h.queries.ListContextsByJob(ctx, job.ID)
	contextsOut := make([]map[string]any, 0, len(ctxRows))
	for _, c := range ctxRows {
		contextsOut = append(contextsOut, map[string]any{
			"id":       c.ID,
			"name":     c.Name,
			"category": c.Category,
			"content":  c.Content,
		})
	}

	checkerCfg := resolveJobQCConfig(ctx, h.queries, h.qcCfg, job)

	RespondJSON(w, http.StatusOK, map[string]any{
		"article": toArticleDetail(art),
		"site": map[string]any{
			"id":    site.ID,
			"host":  site.Host,
			"url":   site.Url,
			"pages": pagesOut,
		},
		"cluster": map[string]any{
			"id":           cluster.ID,
			"name":         cluster.Name,
			"intent":       cluster.Intent.String,
			"score":        cluster.Score.Float32,
			"main_keyword": mainKeyword,
			"keywords":     keywordsOut,
		},
		"brand_contexts": contextsOut,
		"requirements":   textPtr(job.Requirements.String, job.Requirements.Valid),
		"qc_rules": map[string]any{
			"min_words":                          checkerCfg.MinWords,
			"max_words":                          checkerCfg.MaxWords,
			"max_meta_title_len":                 checkerCfg.MaxMetaTitleLen,
			"max_meta_desc_len":                  checkerCfg.MaxMetaDescLen,
			"max_keyword_density":                checkerCfg.MaxKeywordDensity,
			"require_single_h1":                  true,
			"require_h2_sections":                true,
			"require_keyword_in_h1":              true,
			"require_keyword_in_first_paragraph": true,
			"main_keyword_exact_substring":       mainKeyword,
		},
	})
}

type SubmitArticleDraftRequest struct {
	Title              string          `json:"title"`
	MetaTitle          string          `json:"meta_title"`
	MetaDescription    string          `json:"meta_description"`
	Body               string          `json:"body"`
	Brief              json.RawMessage `json:"brief,omitempty"`
	Author             string          `json:"author,omitempty"`
	SelfScore          *float64        `json:"self_score,omitempty"`
	SelfSummary        string          `json:"self_summary,omitempty"`
	CompleteJobIfReady *bool           `json:"complete_job_if_ready,omitempty"`
}

// SubmitDraft lets an external AI agent (e.g. Gemini/Claude via MCP) or human editor
// save an authored SEO article directly into Unblo, run goldmark programmatic QC,
// store a version snapshot, compute its dedup embedding, and optionally finish the job.
func (h *ArticlesHandler) SubmitDraft(w http.ResponseWriter, r *http.Request) {
	articleID, ok := parseIDParam(w, r, "id", "article")
	if !ok {
		return
	}

	var req SubmitArticleDraftRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	title := strings.TrimSpace(strings.ReplaceAll(req.Title, "\x00", ""))
	metaTitle := strings.TrimSpace(strings.ReplaceAll(req.MetaTitle, "\x00", ""))
	metaDesc := strings.TrimSpace(strings.ReplaceAll(req.MetaDescription, "\x00", ""))
	body := strings.TrimSpace(strings.ReplaceAll(req.Body, "\x00", ""))
	author := strings.TrimSpace(strings.ReplaceAll(req.Author, "\x00", ""))
	if author == "" {
		author = "external-agent"
	}

	if title == "" || body == "" {
		RespondError(w, http.StatusBadRequest, "title and body are required")
		return
	}
	if metaTitle == "" {
		metaTitle = title
	}
	if len(req.Brief) > 0 && !isJSONObject(req.Brief) {
		RespondError(w, http.StatusBadRequest, "brief must be a valid JSON object")
		return
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)
	qtx := h.queries.WithTx(tx)

	current, err := qtx.GetArticle(ctx, articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "article not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "get article error")
		return
	}

	cluster, err := qtx.GetCluster(ctx, current.ClusterID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get cluster error")
		return
	}

	mainKeyword := cluster.Name
	if kws, err := qtx.ListKeywordsByCluster(ctx, pgtype.Int8{Int64: current.ClusterID, Valid: true}); err == nil {
		for _, k := range kws {
			if k.IsMain {
				mainKeyword = k.Phrase
				break
			}
		}
	}
	if len(req.Brief) > 0 {
		var b struct {
			MainKeyword string `json:"main_keyword"`
		}
		if json.Unmarshal(req.Brief, &b) == nil && strings.TrimSpace(b.MainKeyword) != "" {
			mainKeyword = strings.TrimSpace(b.MainKeyword)
		}
	}

	job, err := qtx.GetJob(ctx, current.JobID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "get job error")
		return
	}

	// Preserve existing article body as a snapshot only if it differs from the latest snapshot.
	if current.Body.Valid && strings.TrimSpace(current.Body.String) != "" {
		needPreSnapshot := true
		if versions, err := qtx.ListArticleVersions(ctx, current.ID); err == nil && len(versions) > 0 {
			latest := versions[0]
			if latest.Body.String == current.Body.String &&
				latest.Title.String == current.Title.String &&
				latest.MetaTitle.String == current.MetaTitle.String &&
				latest.MetaDescription.String == current.MetaDescription.String {
				needPreSnapshot = false
			}
		}
		if needPreSnapshot {
			_, _ = qtx.CreateArticleVersion(ctx, db.CreateArticleVersionParams{
				ArticleID:       current.ID,
				Title:           current.Title,
				MetaTitle:       current.MetaTitle,
				MetaDescription: current.MetaDescription,
				Body:            current.Body,
				Brief:           current.Brief,
				QcReport:        current.QcReport,
				Reason:          "before_external_draft",
			})
		}
	}

	// Run real goldmark programmatic SEO QC using job preset/override word limits.
	effectiveQCCfg := resolveJobQCConfig(ctx, qtx, h.qcCfg, job)
	checker := qc.NewChecker(effectiveQCCfg, nil)
	prog := checker.RunProgrammatic(qc.ArticleInput{
		MainKeyword:     mainKeyword,
		MinWords:        effectiveQCCfg.MinWords,
		MaxWords:        effectiveQCCfg.MaxWords,
		Title:           title,
		MetaTitle:       metaTitle,
		MetaDescription: metaDesc,
		Body:            body,
	})
	report := qc.Report{
		Passed:       prog.Passed,
		Programmatic: prog,
		AllIssues:    append([]string(nil), prog.Issues...),
	}
	if req.SelfScore != nil {
		score := *req.SelfScore
		if score < 0 {
			score = 0
		}
		if score > 10 {
			score = 10
		}
		summary := strings.TrimSpace(strings.ReplaceAll(req.SelfSummary, "\x00", ""))
		if summary == "" {
			summary = fmt.Sprintf("Статья подготовлена внешним агентом (%s) и проверена программным аудитом goldmark.", author)
		}
		judgePassed := score >= 6.5 && prog.Passed
		report.Judge = &qc.JudgeResult{
			Score:   score,
			Passed:  judgePassed,
			Issues:  append([]string(nil), prog.Issues...),
			Summary: summary,
		}
		if !judgePassed {
			report.Passed = false
		}
	}

	qcBytes, _ := json.Marshal(report)

	status := "checked"
	if !report.Passed {
		status = "generated"
	}

	// Compute embedding using the same Embedder configured for the worker so pgvector
	// cosine distances live in a single consistent vector space.
	var emb *pgvector.Vector
	embedder := h.embedder
	if embedder == nil {
		embedder = llm.NewLocalHashEmbedder()
	}
	if vecs, err := embedder.Embed(ctx, []string{title + "\n" + body}); err == nil && len(vecs) > 0 {
		v := pgvector.NewVector(vecs[0])
		emb = &v
	} else if err != nil {
		slog.Warn("external draft embedding failed", "article_id", articleID, "error", err)
	}

	var briefBytes []byte
	if len(req.Brief) > 0 {
		briefBytes = req.Brief
	}

	saved, err := qtx.SaveExternalArticleDraft(ctx, db.SaveExternalArticleDraftParams{
		ID:              articleID,
		Title:           pgtype.Text{String: title, Valid: true},
		MetaTitle:       pgtype.Text{String: metaTitle, Valid: true},
		MetaDescription: pgtype.Text{String: metaDesc, Valid: true},
		Body:            pgtype.Text{String: body, Valid: true},
		Brief:           briefBytes,
		QcReport:        qcBytes,
		Embedding:       emb,
		Status:          status,
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "save article draft error")
		return
	}

	_, _ = qtx.CreateArticleVersion(ctx, db.CreateArticleVersionParams{
		ArticleID:       saved.ID,
		Title:           saved.Title,
		MetaTitle:       saved.MetaTitle,
		MetaDescription: saved.MetaDescription,
		Body:            saved.Body,
		Brief:           saved.Brief,
		QcReport:        saved.QcReport,
		Reason:          "external_draft:" + author,
	})

	_, _ = qtx.CreateJobEvent(ctx, db.CreateJobEventParams{
		JobID:     current.JobID,
		ArticleID: pgtype.Int8{Int64: articleID, Valid: true},
		EventType: "external_draft_submitted",
		Message:   fmt.Sprintf("Внешний агент (%s) сохранил статью #%d (%d слов, QC passed=%v)", author, articleID, prog.WordCount, report.Passed),
	})

	jobStatus := job.Status
	completeIfReady := true
	if req.CompleteJobIfReady != nil {
		completeIfReady = *req.CompleteJobIfReady
	}
	if completeIfReady && report.Passed && (job.Status == "awaiting_approval" || job.Status == "generating" || job.Status == "pending") {
		if allArts, err := qtx.ListArticlesByJob(ctx, current.JobID); err == nil && len(allArts) > 0 {
			allReady := true
			for _, a := range allArts {
				if a.Status != "checked" && a.Status != "published" && a.Status != "cancelled" {
					allReady = false
					break
				}
			}
			if allReady {
				if err := qtx.UpdateJobStatus(ctx, db.UpdateJobStatusParams{ID: current.JobID, Status: "done"}); err == nil {
					jobStatus = "done"
					_, _ = qtx.CreateJobEvent(ctx, db.CreateJobEventParams{
						JobID:     current.JobID,
						EventType: "job_completed",
						Message:   fmt.Sprintf("Задание #%d завершено после сохранения статьи от %s", current.JobID, author),
					})
				}
			}
		}
	}

	var siteURL string
	if site, err := qtx.GetSite(ctx, job.SiteID); err == nil {
		siteURL = site.Url
	}

	if err := tx.Commit(ctx); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}

	// Publish passing external drafts via WebhookPublisher when configured (same as worker flow).
	if status == "checked" && h.pub != nil && h.pub.Enabled() {
		payload := publisher.ArticlePayload{
			ID:              saved.ID,
			JobID:           saved.JobID,
			ClusterID:       saved.ClusterID,
			SiteURL:         siteURL,
			Title:           title,
			MetaTitle:       metaTitle,
			MetaDescription: metaDesc,
			Body:            body,
			Brief:           rawJSON(saved.Brief),
			QCReport:        rawJSON(saved.QcReport),
		}
		go func() {
			pubCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := h.pub.Publish(pubCtx, payload); err != nil {
				slog.Warn("external draft webhook publish failed", "article_id", saved.ID, "error", err)
				return
			}
			_ = h.queries.UpdateArticleStatus(pubCtx, db.UpdateArticleStatusParams{
				ID:     saved.ID,
				Status: "published",
			})
			_, _ = h.queries.CreateJobEvent(pubCtx, db.CreateJobEventParams{
				JobID:     saved.JobID,
				ArticleID: pgtype.Int8{Int64: saved.ID, Valid: true},
				EventType: "article_published",
				Message:   fmt.Sprintf("Статья #%d опубликована по webhook после сохранения от %s", saved.ID, author),
			})
		}()
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"article":    toArticleDetail(saved),
		"qc_report":  report,
		"job_status": jobStatus,
	})
}

func resolveJobQCConfig(ctx context.Context, q *db.Queries, base config.QCConfig, job db.Job) config.QCConfig {
	cfg := base
	if cfg.MinWords <= 0 {
		cfg.MinWords = 300
	}
	if cfg.MaxWords <= 0 {
		cfg.MaxWords = 3500
	}
	if cfg.MaxMetaTitleLen <= 0 {
		cfg.MaxMetaTitleLen = 60
	}
	if cfg.MaxMetaDescLen <= 0 {
		cfg.MaxMetaDescLen = 160
	}
	if cfg.MaxKeywordDensity <= 0 {
		cfg.MaxKeywordDensity = 0.06
	}
	if job.PresetID.Valid {
		if preset, err := q.GetPreset(ctx, job.PresetID.Int64); err == nil {
			if preset.MinWords.Valid && preset.MinWords.Int32 > 0 {
				cfg.MinWords = int(preset.MinWords.Int32)
			}
			if preset.MaxWords.Valid && preset.MaxWords.Int32 > 0 {
				cfg.MaxWords = int(preset.MaxWords.Int32)
			}
		}
	}
	if len(job.LlmConfig) > 0 {
		var ov struct {
			MinWords int `json:"min_words"`
			MaxWords int `json:"max_words"`
		}
		if json.Unmarshal(job.LlmConfig, &ov) == nil {
			if ov.MinWords > 0 {
				cfg.MinWords = ov.MinWords
			}
			if ov.MaxWords > 0 {
				cfg.MaxWords = ov.MaxWords
			}
		}
	}
	return cfg
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return false
	}
	return json.Valid(trimmed)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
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
