package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"writing-block/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// JobLLMOverride represents per-job settings stored in jobs.llm_config JSONB.
type JobLLMOverride struct {
	Provider          string   `json:"provider,omitempty"`
	Model             string   `json:"model,omitempty"`
	CheapModel        string   `json:"cheap_model,omitempty"`
	Temperature       *float64 `json:"temperature,omitempty"`
	Tone              string   `json:"tone,omitempty"`
	TargetAudience    string   `json:"target_audience,omitempty"`
	MinWords          int      `json:"min_words,omitempty"`
	MaxWords          int      `json:"max_words,omitempty"`
	EnableLLMJudge    *bool    `json:"enable_llm_judge,omitempty"`
	ExtraInstructions string   `json:"extra_instructions,omitempty"`
	Restrictions      string   `json:"restrictions,omitempty"`
}

// JobRuntime holds the merged preset + per-job overrides + selected model contexts.
type JobRuntime struct {
	Provider          string
	Model             string
	CheapModel        string
	Temperature       float64
	Tone              string
	TargetAudience    string
	MinWords          int
	MaxWords          int
	EnableLLMJudge    *bool
	ExtraInstructions string
	Restrictions      string
	BrandContext      string
}

func (w *Worker) loadJobRuntime(ctx context.Context, job db.Job) JobRuntime {
	rt := JobRuntime{
		MinWords: w.cfg.QC.MinWords,
		MaxWords: w.cfg.QC.MaxWords,
	}

	// 1. Apply preset if attached.
	if job.PresetID.Valid {
		preset, err := w.queries.GetPreset(ctx, job.PresetID.Int64)
		if err == nil {
			if preset.LlmProvider.Valid {
				rt.Provider = strings.TrimSpace(preset.LlmProvider.String)
			}
			if preset.LlmModel.Valid {
				rt.Model = strings.TrimSpace(preset.LlmModel.String)
			}
			if preset.LlmCheapModel.Valid {
				rt.CheapModel = strings.TrimSpace(preset.LlmCheapModel.String)
			}
			if preset.Temperature.Valid && preset.Temperature.Float32 > 0 {
				rt.Temperature = float64(preset.Temperature.Float32)
			}
			if preset.Tone.Valid {
				rt.Tone = preset.Tone.String
			}
			if preset.TargetAudience.Valid {
				rt.TargetAudience = preset.TargetAudience.String
			}
			if preset.MinWords.Valid && preset.MinWords.Int32 > 0 {
				rt.MinWords = int(preset.MinWords.Int32)
			}
			if preset.MaxWords.Valid && preset.MaxWords.Int32 > 0 {
				rt.MaxWords = int(preset.MaxWords.Int32)
			}
			v := preset.EnableLlmJudge
			rt.EnableLLMJudge = &v
			if preset.ExtraInstructions.Valid {
				rt.ExtraInstructions = preset.ExtraInstructions.String
			}
			if preset.Restrictions.Valid {
				rt.Restrictions = preset.Restrictions.String
			}
		}
	}

	// 2. Apply explicit per-job overrides on top of preset.
	if len(job.LlmConfig) > 0 {
		var ov JobLLMOverride
		if err := json.Unmarshal(job.LlmConfig, &ov); err == nil {
			if ov.Provider != "" {
				rt.Provider = strings.TrimSpace(ov.Provider)
			}
			if ov.Model != "" {
				rt.Model = strings.TrimSpace(ov.Model)
			}
			if ov.CheapModel != "" {
				rt.CheapModel = strings.TrimSpace(ov.CheapModel)
			}
			if ov.Temperature != nil && *ov.Temperature > 0 {
				rt.Temperature = *ov.Temperature
			}
			if ov.Tone != "" {
				rt.Tone = ov.Tone
			}
			if ov.TargetAudience != "" {
				rt.TargetAudience = ov.TargetAudience
			}
			if ov.MinWords > 0 {
				rt.MinWords = ov.MinWords
			}
			if ov.MaxWords > 0 {
				rt.MaxWords = ov.MaxWords
			}
			if ov.EnableLLMJudge != nil {
				rt.EnableLLMJudge = ov.EnableLLMJudge
			}
			if ov.ExtraInstructions != "" {
				rt.ExtraInstructions = ov.ExtraInstructions
			}
			if ov.Restrictions != "" {
				rt.Restrictions = ov.Restrictions
			}
		}
	}

	// 3. Load and format selected model contexts attached to this job.
	contexts, err := w.queries.ListContextsByJob(ctx, job.ID)
	if err == nil && len(contexts) > 0 {
		var b strings.Builder
		for _, c := range contexts {
			fmt.Fprintf(&b, "### [%s] %s\n%s\n\n", c.Category, c.Name, strings.TrimSpace(c.Content))
		}
		rt.BrandContext = strings.TrimSpace(b.String())
	}

	return rt
}

func parseCustomSeeds(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var seeds []string
	if err := json.Unmarshal(raw, &seeds); err != nil {
		return nil
	}
	out := make([]string, 0, len(seeds))
	for _, s := range seeds {
		if t := strings.TrimSpace(strings.ToLower(s)); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (w *Worker) logEvent(ctx context.Context, jobID int64, articleID *int64, eventType, message string, meta map[string]any) {
	if w.queries == nil {
		return
	}
	var artID pgtype.Int8
	if articleID != nil && *articleID > 0 {
		artID = pgtype.Int8{Int64: *articleID, Valid: true}
	}
	var metaBytes []byte
	if len(meta) > 0 {
		metaBytes, _ = json.Marshal(meta)
	}
	if _, err := w.queries.CreateJobEvent(ctx, db.CreateJobEventParams{
		JobID:     jobID,
		ArticleID: artID,
		EventType: eventType,
		Message:   message,
		Metadata:  metaBytes,
	}); err != nil && ctx.Err() == nil {
		slog.Debug("failed to write job event", "job_id", jobID, "event_type", eventType, "error", err)
	}
}

func (w *Worker) saveArticleSnapshot(ctx context.Context, article db.Article, reason string) {
	if w.queries == nil || !article.Body.Valid || strings.TrimSpace(article.Body.String) == "" {
		return
	}
	if _, err := w.queries.CreateArticleVersion(ctx, db.CreateArticleVersionParams{
		ArticleID:       article.ID,
		Title:           article.Title,
		MetaTitle:       article.MetaTitle,
		MetaDescription: article.MetaDescription,
		Body:            article.Body,
		Brief:           article.Brief,
		QcReport:        article.QcReport,
		Reason:          reason,
	}); err != nil {
		slog.Warn("failed to save article version snapshot", "article_id", article.ID, "reason", reason, "error", err)
	}
}
