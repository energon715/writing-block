package worker

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"unblo-service/internal/db"
	"unblo-service/internal/semantic"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

func (w *Worker) stepPlanning(ctx context.Context, job db.Job) error {
	// Idempotency: if articles already planned, move forward cleanly.
	existing, err := w.queries.ListArticlesByJob(ctx, job.ID)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		slog.Info("planning already completed for job, skipping", "job_id", job.ID, "articles", len(existing))
		return nil
	}

	rawKeywords, err := w.queries.ListKeywordsByJob(ctx, job.ID)
	if err != nil {
		return fmt.Errorf("list keywords: %w", err)
	}
	if len(rawKeywords) == 0 {
		return fmt.Errorf("no keywords found for planning")
	}

	scored := make([]semantic.ScoredKeyword, 0, len(rawKeywords))
	for _, kw := range rawKeywords {
		var emb []float32
		if kw.Embedding != nil {
			emb = kw.Embedding.Slice()
		}
		intent := strings.TrimSpace(kw.Intent.String)
		if intent == "" {
			intent = heuristicIntent(kw.Phrase)
		}
		scored = append(scored, semantic.ScoredKeyword{
			ID:         kw.ID,
			Phrase:     kw.Phrase,
			Shows:      int(kw.Shows),
			FreqGroup:  kw.FreqGroup.String,
			Intent:     intent,
			Score:      float64(kw.Score.Float32),
			IsExcluded: kw.IsExcluded,
			Embedding:  emb,
		})
	}

	clusters := semantic.ClusterKeywords(scored, w.cfg.Semantic.ClusterSimilarityThreshold)
	if len(clusters) == 0 {
		// If every keyword was marked excluded by strict thresholds, relax exclusion once.
		for i := range scored {
			scored[i].IsExcluded = false
		}
		clusters = semantic.ClusterKeywords(scored, w.cfg.Semantic.ClusterSimilarityThreshold)
	}
	if len(clusters) == 0 {
		return fmt.Errorf("clustering produced 0 clusters")
	}

	// Deduplicate clusters against existing site pages and previously generated articles via pgvector.
	type skippedCluster struct {
		cluster semantic.Cluster
		maxSim  float64
	}
	deduped := make([]semantic.Cluster, 0, len(clusters))
	skipped := make([]skippedCluster, 0)

	for _, cl := range clusters {
		if len(cl.Centroid) == 0 {
			deduped = append(deduped, cl)
			continue
		}

		pv := pgvector.NewVector(cl.Centroid)
		pageDist, err := w.queries.MinPageDistanceForSite(ctx, db.MinPageDistanceForSiteParams{
			SiteID:    job.SiteID,
			Embedding: &pv,
		})
		if err != nil {
			pageDist = 1.0
		}

		articleDist, err := w.queries.MinArticleDistanceForSite(ctx, db.MinArticleDistanceForSiteParams{
			SiteID:    job.SiteID,
			Embedding: &pv,
		})
		if err != nil {
			articleDist = 1.0
		}

		pageSim := 1.0 - pageDist
		articleSim := 1.0 - articleDist
		maxSim := max(pageSim, articleSim)
		if maxSim >= w.cfg.Semantic.DedupSimilarityThreshold {
			slog.Info("skipping duplicate cluster topic",
				"job_id", job.ID,
				"topic", cl.Name,
				"page_sim", pageSim,
				"article_sim", articleSim,
			)
			skipped = append(skipped, skippedCluster{cluster: cl, maxSim: maxSim})
			continue
		}
		deduped = append(deduped, cl)
	}

	selected := deduped
	target := int(job.ArticlesCount)
	if len(selected) < target && len(skipped) > 0 {
		// Sort skipped clusters by lowest similarity first (tie-break by score DESC).
		slices.SortFunc(skipped, func(a, b skippedCluster) int {
			if c := cmp.Compare(a.maxSim, b.maxSim); c != 0 {
				return c
			}
			return cmp.Compare(b.cluster.Score, a.cluster.Score)
		})
		needed := target - len(selected)
		if needed > len(skipped) {
			needed = len(skipped)
		}
		for _, item := range skipped[:needed] {
			selected = append(selected, item.cluster)
		}
	}
	if len(selected) > target {
		selected = selected[:target]
	}

	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	qtx := w.queries.WithTx(tx)

	for _, cl := range selected {
		dbCluster, err := qtx.CreateCluster(ctx, db.CreateClusterParams{
			JobID:  job.ID,
			Name:   cl.Name,
			Intent: pgtype.Text{String: cl.Intent, Valid: true},
			Score:  pgtype.Float4{Float32: float32(cl.Score), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("create cluster %q: %w", cl.Name, err)
		}

		for _, kw := range cl.Keywords {
			if err := qtx.AssignKeywordCluster(ctx, db.AssignKeywordClusterParams{
				ID:        kw.ID,
				ClusterID: pgtype.Int8{Int64: dbCluster.ID, Valid: true},
				IsMain:    kw.ID == cl.MainKeyword.ID,
			}); err != nil {
				return fmt.Errorf("assign keyword %d to cluster %d: %w", kw.ID, dbCluster.ID, err)
			}
		}

		if _, err := qtx.CreateArticle(ctx, db.CreateArticleParams{
			JobID:     job.ID,
			ClusterID: dbCluster.ID,
		}); err != nil {
			return fmt.Errorf("create article for cluster %d: %w", dbCluster.ID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	topics := make([]string, 0, len(selected))
	for _, cl := range selected {
		topics = append(topics, cl.Name)
	}
	w.logEvent(ctx, job.ID, nil, "planning_completed", fmt.Sprintf("Выбрано тем: %d", len(selected)), map[string]any{
		"topics": topics,
	})
	slog.Info("planning completed", "job_id", job.ID, "clusters_selected", len(selected))
	return nil
}
