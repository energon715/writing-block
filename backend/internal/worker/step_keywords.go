package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"unblo-service/internal/db"
	"unblo-service/internal/keywords"
	"unblo-service/internal/llm"
	"unblo-service/internal/semantic"
	"unblo-service/prompts"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

type seedsResponse struct {
	Seeds []string `json:"seeds"`
}

type intentItem struct {
	Phrase string `json:"phrase"`
	Intent string `json:"intent"`
}

type intentResponse struct {
	Items []intentItem `json:"items"`
}

func (w *Worker) stepCollectingKeywords(ctx context.Context, job db.Job) error {
	site, err := w.queries.GetSite(ctx, job.SiteID)
	if err != nil {
		return fmt.Errorf("get site: %w", err)
	}

	pages, err := w.queries.ListPagesBySite(ctx, site.ID)
	if err != nil {
		return fmt.Errorf("list pages: %w", err)
	}

	rt := w.loadJobRuntime(ctx, job)

	// 1. Use custom seeds if provided, otherwise extract seeds via cheap LLM.
	seeds := parseCustomSeeds(job.CustomSeeds)
	if len(seeds) == 0 {
		seeds, err = w.extractSeeds(ctx, site, job, pages, rt)
		if err != nil {
			return fmt.Errorf("extract seeds: %w", err)
		}
	}
	slog.Info("seeds extracted", "job_id", job.ID, "count", len(seeds), "seeds", seeds)
	w.logEvent(ctx, job.ID, nil, "seeds_ready", fmt.Sprintf("Подготовлено %d затравок (seeds)", len(seeds)), map[string]any{
		"seeds": seeds,
	})

	// 2. Expand seeds via KeywordSource (Wordstat or mock).
	expanded, err := w.keywords.Expand(ctx, seeds)
	if err != nil {
		return fmt.Errorf("expand keywords: %w", err)
	}
	if len(expanded) == 0 {
		return fmt.Errorf("keyword source returned 0 keywords")
	}

	// Sort deterministically by monthly shows DESC before capping so high-demand queries are preserved.
	slices.SortFunc(expanded, func(a, b keywords.Keyword) int {
		if a.Shows != b.Shows {
			return b.Shows - a.Shows
		}
		return strings.Compare(a.Phrase, b.Phrase)
	})

	// Cap keyword volume per job to keep embedding & LLM costs bounded.
	const maxKeywords = 200
	if len(expanded) > maxKeywords {
		expanded = expanded[:maxKeywords]
	}

	// 3. Batch-classify search intent via cheap LLM.
	phrases := make([]string, len(expanded))
	maxShows := 1
	for i, kw := range expanded {
		phrases[i] = kw.Phrase
		if kw.Shows > maxShows {
			maxShows = kw.Shows
		}
	}
	intents := w.classifyIntents(ctx, job.ID, phrases, rt)

	// 4. Embed phrases and compute site centroid for relevance scoring.
	var phraseVecs [][]float32
	if w.embedder != nil {
		vecs, err := w.embedder.Embed(ctx, phrases)
		if err != nil {
			slog.Warn("keyword embedding failed, proceeding without vectors", "job_id", job.ID, "error", err)
		} else {
			phraseVecs = vecs
		}
	}

	siteCentroid := computeSiteCentroid(pages)

	// 5. Score keywords and persist into DB.
	saved := 0
	for i, kw := range expanded {
		freqGroup := semantic.ClassifyFrequency(kw.Shows, w.cfg.Semantic.HighFreqThreshold, w.cfg.Semantic.MidFreqThreshold)
		intent := intents[strings.ToLower(kw.Phrase)]
		if intent == "" {
			intent = semantic.IntentInformational
		}

		siteSim := 0.65 // neutral relevance when site has no embedded pages
		var embPtr *pgvector.Vector
		if i < len(phraseVecs) && len(phraseVecs[i]) > 0 {
			pv := pgvector.NewVector(phraseVecs[i])
			embPtr = &pv
			if len(siteCentroid) > 0 {
				rawSim := semantic.CosineSimilarity(phraseVecs[i], siteCentroid)
				// Scale cosine similarity cleanly into [0..1]
				siteSim = (rawSim + 1.0) / 2.0
			}
		}

		score := semantic.ComputeScore(kw.Shows, maxShows, freqGroup, intent, siteSim)
		excluded := score < w.cfg.Semantic.MinScore || intent == semantic.IntentNavigational

		if _, err := w.queries.UpsertKeyword(ctx, db.UpsertKeywordParams{
			JobID:      job.ID,
			Phrase:     kw.Phrase,
			Shows:      int32(kw.Shows),
			FreqGroup:  pgtype.Text{String: freqGroup, Valid: true},
			Intent:     pgtype.Text{String: intent, Valid: true},
			Score:      pgtype.Float4{Float32: float32(score), Valid: true},
			IsExcluded: excluded,
			Embedding:  embPtr,
		}); err != nil {
			return fmt.Errorf("upsert keyword %q: %w", kw.Phrase, err)
		}
		saved++
	}

	slog.Info("keywords collected and scored", "job_id", job.ID, "total", saved)
	return nil
}

func (w *Worker) extractSeeds(ctx context.Context, site db.Site, job db.Job, pages []db.Page, rt JobRuntime) ([]string, error) {
	summary := buildPagesSummary(pages, 6000)
	if summary == "" {
		summary = fmt.Sprintf("Сайт: %s (страницы недоступны, опирайся на домен и требования пользователя)", site.Url)
	}

	promptText, err := prompts.RenderExtractSeeds(prompts.ExtractSeedsData{
		SiteURL:      site.Url,
		Requirements: job.Requirements.String,
		BrandContext: rt.BrandContext,
		PagesSummary: summary,
	})
	if err != nil {
		return nil, err
	}

	resp, err := w.llm.Generate(ctx, llm.GenerateRequest{
		Step:         "extract_seeds",
		Cheap:        true,
		Provider:     rt.Provider,
		Model:        rt.CheapModel,
		SystemPrompt: "Ты SEO-аналитик. Возвращай строго валидный JSON.",
		Messages:     []llm.Message{{Role: "user", Content: promptText}},
		MaxTokens:    2000,
		Temperature:  0.3,
		JSONMode:     true,
	})
	if err != nil {
		return nil, err
	}

	var parsed seedsResponse
	if err := json.Unmarshal([]byte(llm.ExtractJSON(resp.Text)), &parsed); err != nil {
		slog.Warn("failed to parse seeds json, falling back to page headings", "job_id", job.ID, "error", err)
	}

	clean := make([]string, 0, len(parsed.Seeds))
	seen := make(map[string]struct{})
	for _, s := range parsed.Seeds {
		s = strings.TrimSpace(strings.ToLower(s))
		if s == "" {
			continue
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			clean = append(clean, s)
		}
	}

	if len(clean) == 0 {
		// Fallback to page H1/titles or host name.
		for _, p := range pages {
			candidate := strings.TrimSpace(p.H1.String)
			if candidate == "" {
				candidate = strings.TrimSpace(p.Title.String)
			}
			if candidate != "" && len(clean) < 10 {
				clean = append(clean, candidate)
			}
		}
	}
	if len(clean) == 0 {
		if job.Requirements.Valid && strings.TrimSpace(job.Requirements.String) != "" {
			clean = append(clean, strings.TrimSpace(job.Requirements.String))
		} else {
			clean = append(clean, site.Host)
		}
	}

	if len(clean) > 20 {
		clean = clean[:20]
	}
	return clean, nil
}

func (w *Worker) classifyIntents(ctx context.Context, jobID int64, phrases []string, rt JobRuntime) map[string]string {
	result := make(map[string]string, len(phrases))
	const batchSize = 25

	for i := 0; i < len(phrases); i += batchSize {
		if ctx.Err() != nil {
			break
		}
		end := i + batchSize
		if end > len(phrases) {
			end = len(phrases)
		}
		batch := phrases[i:end]

		promptText, err := prompts.RenderClassifyIntent(prompts.ClassifyIntentData{Phrases: batch})
		if err != nil {
			continue
		}

		resp, err := w.llm.Generate(ctx, llm.GenerateRequest{
			Step:         "classify_intent",
			Cheap:        true,
			Provider:     rt.Provider,
			Model:        rt.CheapModel,
			SystemPrompt: "Ты SEO-аналитик. Возвращай строго валидный JSON.",
			Messages:     []llm.Message{{Role: "user", Content: promptText}},
			MaxTokens:    2500,
			Temperature:  0.1,
			JSONMode:     true,
		})
		if err != nil {
			slog.Warn("intent classification batch failed, defaulting to heuristic", "job_id", jobID, "error", err)
			for _, p := range batch {
				result[strings.ToLower(p)] = heuristicIntent(p)
			}
			continue
		}

		var parsed intentResponse
		if err := json.Unmarshal([]byte(llm.ExtractJSON(resp.Text)), &parsed); err != nil {
			slog.Warn("intent json parse failed, using heuristic", "job_id", jobID, "error", err)
			for _, p := range batch {
				result[strings.ToLower(p)] = heuristicIntent(p)
			}
			continue
		}

		for _, item := range parsed.Items {
			intent := normalizeIntent(item.Intent)
			result[strings.ToLower(strings.TrimSpace(item.Phrase))] = intent
		}
		for _, p := range batch {
			key := strings.ToLower(p)
			if _, ok := result[key]; !ok {
				result[key] = heuristicIntent(p)
			}
		}
	}

	return result
}

func normalizeIntent(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case semantic.IntentCommercial:
		return semantic.IntentCommercial
	case semantic.IntentNavigational:
		return semantic.IntentNavigational
	default:
		return semantic.IntentInformational
	}
}

func heuristicIntent(phrase string) string {
	lower := strings.ToLower(phrase)
	for _, kw := range []string{"цена", "стоимость", "купить", "заказать", "недорого", "прайс", "под ключ"} {
		if strings.Contains(lower, kw) {
			return semantic.IntentCommercial
		}
	}
	for _, kw := range []string{"адрес", "телефон", "контакты", "официальный сайт", "вход", "личный кабинет"} {
		if strings.Contains(lower, kw) {
			return semantic.IntentNavigational
		}
	}
	return semantic.IntentInformational
}

func computeSiteCentroid(pages []db.Page) []float32 {
	vecs := make([][]float32, 0, len(pages))
	for _, p := range pages {
		if p.Embedding != nil {
			vecs = append(vecs, p.Embedding.Slice())
		}
	}
	return semantic.MeanVector(vecs)
}

func buildPagesSummary(pages []db.Page, maxRunes int) string {
	var b strings.Builder
	for i, p := range pages {
		if i >= 15 {
			break
		}
		line := fmt.Sprintf("- URL: %s | Title: %s | H1: %s | Desc: %s\n",
			p.Url, p.Title.String, p.H1.String, p.Description.String)
		snippet := []rune(p.Content.String)
		if len(snippet) > 250 {
			snippet = snippet[:250]
		}
		if len(snippet) > 0 {
			line += "  Текст: " + string(snippet) + "\n"
		}
		if len([]rune(b.String()))+len([]rune(line)) > maxRunes {
			break
		}
		b.WriteString(line)
	}
	return strings.TrimSpace(b.String())
}
