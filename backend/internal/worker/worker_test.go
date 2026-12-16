//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/crawler"
	"unblo-service/internal/db"
	"unblo-service/internal/keywords"
	"unblo-service/internal/llm"
	"unblo-service/internal/publisher"
	"unblo-service/internal/qc"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// TestFullPipelineEndToEnd exercises the entire worker state machine against Postgres + pgvector
// using MockLLM, MockSource, an httptest website, and an httptest webhook publisher.
func TestFullPipelineEndToEnd(t *testing.T) {
	_ = godotenv.Load("../../../.env", "../../.env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("cannot connect to postgres: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}

	queries := db.New(pool)

	// Fake webhook receiver.
	var publishedCount atomic.Int32
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p publisher.ArticlePayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if p.Title == "" || p.Body == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		publishedCount.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	// Create unique test site & job in Postgres (cleanup on finish).
	testHost := fmt.Sprintf("e2e-test-%d.example", time.Now().UnixNano())
	siteID, err := queries.UpsertSite(ctx, db.UpsertSiteParams{
		Host: testHost,
		Url:  "https://" + testHost,
	})
	if err != nil {
		t.Fatalf("upsert site: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM jobs WHERE site_id = $1", siteID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM sites WHERE id = $1", siteID)
	}()

	// Pre-seed one crawled page so we don't hit external network during e2e test.
	_, err = queries.UpsertPage(ctx, db.UpsertPageParams{
		SiteID:      siteID,
		Url:         "https://" + testHost + "/",
		StatusCode:  200,
		Title:       pgtype.Text{String: "Стоматология Смайл-Дент", Valid: true},
		H1:          pgtype.Text{String: "Имплантация и лечение зубов", Valid: true},
		Description: pgtype.Text{String: "Современная стоматологическая клиника", Valid: true},
		Content:     pgtype.Text{String: "Имплантация зубов, уход за зубными имплантами, протезирование зубов и профессиональная гигиена.", Valid: true},
	})
	if err != nil {
		t.Fatalf("seed page: %v", err)
	}
	if err := queries.MarkSiteCrawled(ctx, siteID); err != nil {
		t.Fatalf("mark crawled: %v", err)
	}

	job, err := queries.CreateJob(ctx, db.CreateJobParams{
		SiteID:        siteID,
		ArticlesCount: 2,
		Requirements:  pgtype.Text{String: "Писать простым языком для пациентов", Valid: true},
		StartAfter:    pgtype.Timestamptz{Time: time.Now(), Valid: true},
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}

	cfg := &config.Config{
		Worker: config.WorkerConfig{
			GoroutineNumber:    1,
			BaseCheckDelay:     50 * time.Millisecond,
			LockDuration:       time.Minute,
			LeaseRenewInterval: 10 * time.Second,
			MaxTries:           2,
		},
		Crawler: config.CrawlerConfig{
			MaxPages:      5,
			FreshnessDays: 30,
		},
		LLM: config.LLMConfig{
			Provider:     "mock",
			JobBudgetUSD: 5.0,
		},
		Semantic: config.SemanticConfig{
			HighFreqThreshold:          1000,
			MidFreqThreshold:           100,
			MinScore:                   0.2,
			ClusterSimilarityThreshold: 0.55,
			DedupSimilarityThreshold:   0.90,
		},
		QC: config.QCConfig{
			MinWords:          150,
			MaxWords:          3000,
			MaxMetaTitleLen:   60,
			MaxMetaDescLen:    160,
			MaxKeywordDensity: 0.10,
			MinJudgeScore:     6.5,
			EnableLLMJudge:    true,
		},
		Publisher: config.PublisherConfig{
			WebhookURL: webhookSrv.URL,
			Timeout:    5 * time.Second,
			MaxRetries: 1,
		},
	}

	llmClient, embedder, err := llm.NewFromConfig(cfg.LLM, queries)
	if err != nil {
		t.Fatalf("llm factory: %v", err)
	}

	w := New(Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   crawler.New(cfg.Crawler),
		LLM:       llmClient,
		Embedder:  embedder,
		Keywords:  keywords.NewMockSource("../../testdata/wordstat_mock.json"),
		QC:        qc.NewChecker(cfg.QC, llmClient),
		Publisher: publisher.NewWebhookPublisher(cfg.Publisher),
	})

	// Drive our specific job through every status: pending -> crawling -> collecting_keywords -> planning -> generating -> done.
	for i := 0; i < 10; i++ {
		cur, err := queries.GetJob(ctx, job.ID)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		if cur.Status == "done" {
			break
		}
		if cur.Status == "failed" {
			t.Fatalf("job failed unexpectedly: %s", cur.LastError.String)
		}
		step, ok := w.transitionMap[cur.Status]
		if !ok {
			t.Fatalf("unknown status %q", cur.Status)
		}
		stepCtx := llm.WithCallMeta(ctx, cur.ID, nil)
		if err := step.StepFunc(stepCtx, cur); err != nil {
			t.Fatalf("step %s failed: %v", cur.Status, err)
		}
		if err := queries.UpdateJobStatus(ctx, db.UpdateJobStatusParams{
			ID:     cur.ID,
			Status: step.NextStatus,
		}); err != nil {
			t.Fatalf("update status: %v", err)
		}
	}

	finalJob, err := queries.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("get final job: %v", err)
	}
	if finalJob.Status != "done" {
		t.Fatalf("expected job status done, got %q (last_error=%q)", finalJob.Status, finalJob.LastError.String)
	}

	articles, err := queries.ListArticlesByJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("list articles: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("expected 2 articles, got %d", len(articles))
	}
	for _, a := range articles {
		if a.Status != "published" {
			t.Errorf("article %d expected status published, got %q (last_error=%q)", a.ID, a.Status, a.LastError.String)
		}
		if !a.Body.Valid || a.Body.String == "" {
			t.Errorf("article %d has empty body", a.ID)
		}
		if len(a.Brief) == 0 || len(a.QcReport) == 0 {
			t.Errorf("article %d missing brief or qc_report", a.ID)
		}
	}

	if publishedCount.Load() != 2 {
		t.Fatalf("expected 2 webhook publications, got %d", publishedCount.Load())
	}

	calls, err := queries.ListLLMCallsByJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("list llm_calls: %v", err)
	}
	if len(calls) < 6 {
		t.Fatalf("expected >= 6 llm_calls logged, got %d", len(calls))
	}

	// Verify snapshots (article_versions) and audit log (job_events) were written!
	for _, a := range articles {
		vers, err := queries.ListArticleVersions(ctx, a.ID)
		if err != nil {
			t.Fatalf("list versions for article %d: %v", a.ID, err)
		}
		if len(vers) == 0 {
			t.Errorf("expected saved version snapshots for article %d", a.ID)
		}
	}

	events, err := queries.ListJobEvents(ctx, job.ID)
	if err != nil {
		t.Fatalf("list job events: %v", err)
	}
	if len(events) < 4 {
		t.Fatalf("expected >= 4 audit events, got %d", len(events))
	}
}
