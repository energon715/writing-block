package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"writing-block/internal/db"
	"writing-block/internal/llm"
	"writing-block/internal/publisher"
	"writing-block/internal/qc"
	"writing-block/prompts"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

type ArticleBrief struct {
	MainKeyword       string   `json:"main_keyword"`
	SecondaryKeywords []string `json:"secondary_keywords"`
	Intent            string   `json:"intent"`
	TargetAudience    string   `json:"target_audience"`
	Tone              string   `json:"tone"`
	H1                string   `json:"h1"`
	H2Sections        []string `json:"h2_sections"`
	MinWords          int      `json:"min_words"`
	MaxWords          int      `json:"max_words"`
	SiteFacts         []string `json:"site_facts"`
	Restrictions      []string `json:"restrictions"`
	ExtraNotes        string   `json:"extra_notes"`
}

type generatedArticlePayload struct {
	Title           string `json:"title"`
	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
	Body            string `json:"body"`
}

func (w *Worker) stepGenerating(ctx context.Context, job db.Job) error {
	site, err := w.queries.GetSite(ctx, job.SiteID)
	if err != nil {
		return fmt.Errorf("get site: %w", err)
	}

	pages, err := w.queries.ListPagesBySite(ctx, site.ID)
	if err != nil {
		return fmt.Errorf("list pages: %w", err)
	}
	siteFacts := buildPagesSummary(pages, 4000)

	rt := w.loadJobRuntime(ctx, job)

	articles, err := w.queries.ListArticlesByJob(ctx, job.ID)
	if err != nil {
		return fmt.Errorf("list articles: %w", err)
	}

	for _, article := range articles {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if article.Status == "published" || article.Status == "failed" || article.Status == "cancelled" {
			continue
		}
		if article.Status == "checked" && (w.publisher == nil || !w.publisher.Enabled()) {
			continue
		}

		artID := article.ID
		artCtx := llm.WithCallMeta(ctx, job.ID, &artID)

		if err := w.processSingleArticle(artCtx, job, site, siteFacts, rt, article); err != nil {
			if errors.Is(err, context.Canceled) && ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Error("article processing failed",
				"job_id", job.ID,
				"article_id", article.ID,
				"error", err,
			)
			_ = w.queries.FailArticle(ctx, db.FailArticleParams{
				ID:        article.ID,
				LastError: pgtype.Text{String: err.Error(), Valid: true},
			})
			w.logEvent(ctx, job.ID, &artID, "article_failed", err.Error(), nil)

			if errors.Is(err, llm.ErrBudgetExceeded) {
				return err
			}
		}
	}

	return nil
}

func (w *Worker) processSingleArticle(
	ctx context.Context,
	job db.Job,
	site db.Site,
	siteFacts string,
	rt JobRuntime,
	article db.Article,
) error {
	artID := article.ID

	cluster, err := w.queries.GetCluster(ctx, article.ClusterID)
	if err != nil {
		return fmt.Errorf("get cluster %d: %w", article.ClusterID, err)
	}

	clusterKWs, err := w.queries.ListKeywordsByCluster(ctx, pgtype.Int8{Int64: cluster.ID, Valid: true})
	if err != nil {
		return fmt.Errorf("list cluster keywords: %w", err)
	}

	mainKW := cluster.Name
	var secondaryKWs []string
	for _, kw := range clusterKWs {
		if kw.IsMain {
			mainKW = kw.Phrase
		} else {
			secondaryKWs = append(secondaryKWs, kw.Phrase)
		}
	}
	if len(secondaryKWs) > 10 {
		secondaryKWs = secondaryKWs[:10]
	}

	// Step A: pending -> brief_ready
	if article.Status == "pending" {
		briefBytes, err := w.generateBrief(ctx, site.Url, mainKW, secondaryKWs, cluster.Intent.String, siteFacts, job.Requirements.String, rt)
		if err != nil {
			return fmt.Errorf("generate brief: %w", err)
		}
		if err := w.queries.UpdateArticleBrief(ctx, db.UpdateArticleBriefParams{
			ID:    article.ID,
			Brief: briefBytes,
		}); err != nil {
			return fmt.Errorf("save brief: %w", err)
		}
		article.Brief = briefBytes
		article.Status = "brief_ready"
		w.logEvent(ctx, job.ID, &artID, "brief_ready", "Бриф готов: "+mainKW, map[string]any{"topic": mainKW})
		slog.Info("article brief ready", "job_id", job.ID, "article_id", article.ID, "topic", mainKW)
	}

	var briefObj ArticleBrief
	if len(article.Brief) > 0 {
		_ = json.Unmarshal(article.Brief, &briefObj)
	}
	if briefObj.MainKeyword == "" {
		briefObj.MainKeyword = mainKW
	}

	// Step B: brief_ready -> generated
	if article.Status == "brief_ready" {
		reason := "generated"
		feedback := strings.TrimSpace(article.RegenFeedback.String)
		if feedback != "" {
			reason = "manual_regenerate"
		}
		if err := w.generateAndSaveArticle(ctx, &article, rt, nil, feedback); err != nil {
			return fmt.Errorf("generate article: %w", err)
		}
		w.saveArticleSnapshot(ctx, article, reason)
		w.logEvent(ctx, job.ID, &artID, "article_generated", "Текст сгенерирован: "+article.Title.String, map[string]any{"reason": reason})
		slog.Info("article text generated", "job_id", job.ID, "article_id", article.ID, "title", article.Title.String)
	}

	// Step C: generated -> checked (with up to 1 regeneration on QC failure)
	if article.Status == "generated" {
		report, err := w.evaluateArticleQC(ctx, article, briefObj, rt)
		if err != nil {
			return fmt.Errorf("qc evaluation: %w", err)
		}

		if !report.Passed && article.Attempts == 0 {
			slog.Warn("article failed first QC pass, regenerating once",
				"job_id", job.ID,
				"article_id", article.ID,
				"issues", report.AllIssues,
			)
			reportBytes, _ := json.Marshal(report)
			article.QcReport = reportBytes
			_ = w.queries.UpdateArticleQC(ctx, db.UpdateArticleQCParams{
				ID:        article.ID,
				QcReport:  reportBytes,
				Status:    "generated",
				LastError: pgtype.Text{String: strings.Join(report.AllIssues, "; "), Valid: true},
			})
			w.saveArticleSnapshot(ctx, article, "qc_retry")
			w.logEvent(ctx, job.ID, &artID, "qc_retry", "Перегенерация после замечаний QC", map[string]any{"issues": report.AllIssues})
			article.Attempts++

			if err := w.generateAndSaveArticle(ctx, &article, rt, report.AllIssues, ""); err != nil {
				return fmt.Errorf("regenerate article after qc: %w", err)
			}

			report, err = w.evaluateArticleQC(ctx, article, briefObj, rt)
			if err != nil {
				return fmt.Errorf("qc re-evaluation: %w", err)
			}
		}

		reportBytes, _ := json.Marshal(report)
		article.QcReport = reportBytes
		if report.Passed {
			if err := w.queries.UpdateArticleQC(ctx, db.UpdateArticleQCParams{
				ID:       article.ID,
				QcReport: reportBytes,
				Status:   "checked",
			}); err != nil {
				return fmt.Errorf("save passed qc: %w", err)
			}
			article.Status = "checked"
			w.saveArticleSnapshot(ctx, article, "checked")
			var judgeScore float64
			if report.Judge != nil {
				judgeScore = report.Judge.Score
			}
			w.logEvent(ctx, job.ID, &artID, "article_checked", "Статья прошла проверку качества", map[string]any{
				"judge_score": judgeScore,
				"word_count":  report.Programmatic.WordCount,
			})
			slog.Info("article passed QC", "job_id", job.ID, "article_id", article.ID)
		} else {
			errMsg := "QC failed after regeneration: " + strings.Join(report.AllIssues, "; ")
			if err := w.queries.UpdateArticleQC(ctx, db.UpdateArticleQCParams{
				ID:        article.ID,
				QcReport:  reportBytes,
				Status:    "failed",
				LastError: pgtype.Text{String: errMsg, Valid: true},
			}); err != nil {
				return fmt.Errorf("save failed qc: %w", err)
			}
			w.saveArticleSnapshot(ctx, article, "qc_failed")
			w.logEvent(ctx, job.ID, &artID, "qc_failed", errMsg, map[string]any{"issues": report.AllIssues})
			slog.Warn("article failed QC permanently", "job_id", job.ID, "article_id", article.ID, "issues", report.AllIssues)
			return nil
		}
	}

	// Step D: checked -> published (only when webhook publisher is configured)
	if article.Status == "checked" && w.publisher != nil && w.publisher.Enabled() {
		payload := publisher.ArticlePayload{
			ID:              article.ID,
			JobID:           article.JobID,
			ClusterID:       article.ClusterID,
			SiteURL:         site.Url,
			Title:           article.Title.String,
			MetaTitle:       article.MetaTitle.String,
			MetaDescription: article.MetaDescription.String,
			Body:            article.Body.String,
			Brief:           article.Brief,
			QCReport:        article.QcReport,
		}
		if err := w.publisher.Publish(ctx, payload); err != nil {
			return fmt.Errorf("publish article: %w", err)
		}
		if err := w.queries.UpdateArticleStatus(ctx, db.UpdateArticleStatusParams{
			ID:     article.ID,
			Status: "published",
		}); err != nil {
			return fmt.Errorf("update published status: %w", err)
		}
		w.logEvent(ctx, job.ID, &artID, "article_published", "Статья отправлена во внешний сервис (webhook)", nil)
		slog.Info("article published via webhook", "job_id", job.ID, "article_id", article.ID)
	}

	return nil
}

func (w *Worker) generateBrief(
	ctx context.Context,
	siteURL, mainKW string,
	secondaryKWs []string,
	intent, siteFacts, requirements string,
	rt JobRuntime,
) ([]byte, error) {
	promptText, err := prompts.RenderBrief(prompts.BriefData{
		SiteURL:           siteURL,
		MainKeyword:       mainKW,
		SecondaryKeywords: secondaryKWs,
		Intent:            intent,
		SiteFacts:         siteFacts,
		BrandContext:      rt.BrandContext,
		Requirements:      requirements,
		Tone:              rt.Tone,
		TargetAudience:    rt.TargetAudience,
		MinWords:          rt.MinWords,
		MaxWords:          rt.MaxWords,
		ExtraInstructions: rt.ExtraInstructions,
		Restrictions:      rt.Restrictions,
	})
	if err != nil {
		return nil, err
	}

	resp, err := w.llm.Generate(ctx, llm.GenerateRequest{
		Step:         "brief",
		Provider:     rt.Provider,
		Model:        rt.Model,
		SystemPrompt: "Ты главный SEO-редактор. Отвечай строго валидным JSON.",
		Messages:     []llm.Message{{Role: "user", Content: promptText}},
		MaxTokens:    2500,
		Temperature:  0.4,
		JSONMode:     true,
	})
	if err != nil {
		return nil, err
	}

	rawJSON := llm.ExtractJSON(resp.Text)
	var brief ArticleBrief
	if err := json.Unmarshal([]byte(rawJSON), &brief); err != nil {
		return nil, fmt.Errorf("invalid brief json: %w", err)
	}
	if brief.MainKeyword == "" {
		brief.MainKeyword = mainKW
	}
	return json.Marshal(brief)
}

func (w *Worker) generateAndSaveArticle(
	ctx context.Context,
	article *db.Article,
	rt JobRuntime,
	previousIssues []string,
	editorFeedback string,
) error {
	promptText, err := prompts.RenderArticle(prompts.ArticleData{
		BriefJSON:      string(article.Brief),
		BrandContext:   rt.BrandContext,
		PreviousIssues: previousIssues,
		EditorFeedback: editorFeedback,
	})
	if err != nil {
		return err
	}

	temp := rt.Temperature
	if temp <= 0 {
		temp = 0.6
	}

	resp, err := w.llm.Generate(ctx, llm.GenerateRequest{
		Step:         "generate",
		Provider:     rt.Provider,
		Model:        rt.Model,
		SystemPrompt: "Ты профессиональный SEO-копирайтер. Отвечай строго валидным JSON с полями title, meta_title, meta_description, body.",
		Messages:     []llm.Message{{Role: "user", Content: promptText}},
		MaxTokens:    12000,
		Temperature:  temp,
		JSONMode:     true,
	})
	if err != nil {
		return err
	}

	var payload generatedArticlePayload
	rawJSON := llm.ExtractJSON(resp.Text)
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		return fmt.Errorf("invalid article json: %w", err)
	}
	if strings.TrimSpace(payload.Body) == "" {
		return fmt.Errorf("generated article has empty body")
	}

	var embPtr *pgvector.Vector
	if w.embedder != nil {
		embedText := payload.Title + ". " + payload.MetaDescription + ". " + payload.Body
		if len([]rune(embedText)) > 800 {
			embedText = string([]rune(embedText)[:800])
		}
		if vecs, err := w.embedder.Embed(ctx, []string{embedText}); err == nil && len(vecs) == 1 {
			pv := pgvector.NewVector(vecs[0])
			embPtr = &pv
		}
	}

	if err := w.queries.UpdateArticleContent(ctx, db.UpdateArticleContentParams{
		ID:              article.ID,
		Title:           nullableText(payload.Title),
		MetaTitle:       nullableText(payload.MetaTitle),
		MetaDescription: nullableText(payload.MetaDescription),
		Body:            nullableText(payload.Body),
		Embedding:       embPtr,
	}); err != nil {
		return err
	}

	article.Title = nullableText(payload.Title)
	article.MetaTitle = nullableText(payload.MetaTitle)
	article.MetaDescription = nullableText(payload.MetaDescription)
	article.Body = nullableText(payload.Body)
	article.Status = "generated"
	return nil
}

func (w *Worker) evaluateArticleQC(ctx context.Context, article db.Article, brief ArticleBrief, rt JobRuntime) (qc.Report, error) {
	return w.qc.Evaluate(ctx, qc.ArticleInput{
		MainKeyword:     brief.MainKeyword,
		BriefJSON:       string(article.Brief),
		BrandContext:    rt.BrandContext,
		Provider:        rt.Provider,
		Model:           rt.Model,
		EnableLLMJudge:  rt.EnableLLMJudge,
		MinWords:        brief.MinWords,
		MaxWords:        brief.MaxWords,
		Title:           article.Title.String,
		MetaTitle:       article.MetaTitle.String,
		MetaDescription: article.MetaDescription.String,
		Body:            article.Body.String,
	})
}
