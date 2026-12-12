package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"writing-block/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

func (w *Worker) stepCrawling(ctx context.Context, job db.Job) error {
	// Seed-only mode: if user supplied custom_seeds, skip crawling completely.
	if seeds := parseCustomSeeds(job.CustomSeeds); len(seeds) > 0 {
		slog.Info("custom seeds provided, skipping crawl", "job_id", job.ID, "seeds_count", len(seeds))
		w.logEvent(ctx, job.ID, nil, "crawl_skipped", "Краулинг пропущен: используются заданные seeds", map[string]any{
			"seeds_count": len(seeds),
		})
		return nil
	}

	site, err := w.queries.GetSite(ctx, job.SiteID)
	if err != nil {
		return fmt.Errorf("get site %d: %w", job.SiteID, err)
	}

	freshness := time.Duration(w.cfg.Crawler.FreshnessDays) * 24 * time.Hour
	if freshness <= 0 {
		freshness = 30 * 24 * time.Hour
	}

	existingPages, err := w.queries.ListPagesBySite(ctx, site.ID)
	if err != nil {
		return fmt.Errorf("list site pages: %w", err)
	}

	if site.CrawledAt.Valid && time.Since(site.CrawledAt.Time) < freshness && len(existingPages) > 0 {
		slog.Info("site crawl cache is fresh, skipping crawl",
			"job_id", job.ID,
			"site_id", site.ID,
			"pages", len(existingPages),
			"crawled_at", site.CrawledAt.Time,
		)
		return nil
	}

	slog.Info("crawling site", "job_id", job.ID, "site_id", site.ID, "url", site.Url)

	pages, err := w.crawler.Crawl(ctx, site.Url)
	if err != nil {
		return fmt.Errorf("crawl site %s: %w", site.Url, err)
	}

	if len(pages) == 0 {
		slog.Warn("crawler fetched 0 pages, continuing with url/requirements fallback", "job_id", job.ID, "url", site.Url)
		return nil
	}

	savedPages := make([]db.Page, 0, len(pages))
	embedTexts := make([]string, 0, len(pages))

	for _, p := range pages {
		row, err := w.queries.UpsertPage(ctx, db.UpsertPageParams{
			SiteID:      site.ID,
			Url:         p.URL,
			StatusCode:  int32(p.StatusCode),
			Title:       nullableText(p.Title),
			H1:          nullableText(p.H1),
			Description: nullableText(p.Description),
			Content:     nullableText(p.Content),
		})
		if err != nil {
			slog.Warn("failed to upsert page", "job_id", job.ID, "url", p.URL, "error", err)
			continue
		}
		savedPages = append(savedPages, row)
		embedTexts = append(embedTexts, buildPageEmbedText(p.Title, p.H1, p.Description, p.Content))
	}

	// Generate and persist page embeddings for site relevance scoring and deduplication.
	if w.embedder != nil && len(savedPages) > 0 {
		const batchSize = 16
		for i := 0; i < len(savedPages); i += batchSize {
			end := i + batchSize
			if end > len(savedPages) {
				end = len(savedPages)
			}
			vecs, err := w.embedder.Embed(ctx, embedTexts[i:end])
			if err != nil {
				slog.Warn("page embedding batch failed", "job_id", job.ID, "error", err)
				continue
			}
			for j, vec := range vecs {
				pv := pgvector.NewVector(vec)
				if err := w.queries.UpdatePageEmbedding(ctx, db.UpdatePageEmbeddingParams{
					ID:        savedPages[i+j].ID,
					Embedding: &pv,
				}); err != nil {
					slog.Warn("update page embedding failed", "page_id", savedPages[i+j].ID, "error", err)
				}
			}
		}
	}

	if err := w.queries.MarkSiteCrawled(ctx, site.ID); err != nil {
		return fmt.Errorf("mark site crawled: %w", err)
	}

	slog.Info("crawling finished", "job_id", job.ID, "site_id", site.ID, "saved_pages", len(savedPages))
	return nil
}

func nullableText(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func buildPageEmbedText(title, h1, desc, content string) string {
	var b strings.Builder
	if title != "" {
		b.WriteString(title)
		b.WriteString(". ")
	}
	if h1 != "" && h1 != title {
		b.WriteString(h1)
		b.WriteString(". ")
	}
	if desc != "" {
		b.WriteString(desc)
		b.WriteString(". ")
	}
	runes := []rune(content)
	if len(runes) > 600 {
		runes = runes[:600]
	}
	b.WriteString(string(runes))
	return strings.TrimSpace(b.String())
}
