//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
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

func openStressDB(t *testing.T) (*pgxpool.Pool, *db.Queries) {
	t.Helper()
	_ = godotenv.Load("../../../.env", "../../.env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping worker stress test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, db.New(pool)
}

func makeStressConfig() *config.Config {
	return &config.Config{
		Worker: config.WorkerConfig{
			GoroutineNumber:    4,
			BaseCheckDelay:     30 * time.Millisecond,
			LockDuration:       time.Minute,
			LeaseRenewInterval: 5 * time.Second,
			MaxTries:           2,
		},
		Crawler: config.CrawlerConfig{
			MaxPages:      5,
			FreshnessDays: 30,
		},
		LLM: config.LLMConfig{
			Provider:       "mock",
			JobBudgetUSD:   5.0,
			DailyBudgetUSD: 50.0,
		},
		Semantic: config.SemanticConfig{
			HighFreqThreshold:          1000,
			MidFreqThreshold:           100,
			MinScore:                   0.2,
			ClusterSimilarityThreshold: 0.55,
			DedupSimilarityThreshold:   0.92,
		},
		QC: config.QCConfig{
			MinWords:          150,
			MaxWords:          3000,
			MaxMetaTitleLen:   60,
			MaxMetaDescLen:    160,
			MaxKeywordDensity: 0.12,
			MinJudgeScore:     6.5,
			EnableLLMJudge:    true,
		},
		Publisher: config.PublisherConfig{},
	}
}

func seedSiteAndJob(t *testing.T, ctx context.Context, pool *pgxpool.Pool, queries *db.Queries, articlesCount int32, requireApproval bool) (int64, db.Job) {
	t.Helper()
	host := fmt.Sprintf("stress-%d.example", time.Now().UnixNano())
	siteID, err := queries.UpsertSite(ctx, db.UpsertSiteParams{
		Host: host,
		Url:  "https://" + host,
	})
	if err != nil {
		t.Fatalf("upsert site: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM jobs WHERE site_id = $1", siteID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM sites WHERE id = $1", siteID)
	})

	_, _ = queries.UpsertPage(ctx, db.UpsertPageParams{
		SiteID:     siteID,
		Url:        "https://" + host + "/",
		StatusCode: 200,
		Title:      pgtype.Text{String: "Смайл-Дент", Valid: true},
		H1:         pgtype.Text{String: "Имплантация зубов", Valid: true},
		Content:    pgtype.Text{String: "Имплантация зубов, уход за имплантами, протезирование зубов.", Valid: true},
	})
	_ = queries.MarkSiteCrawled(ctx, siteID)

	seedsJSON, _ := json.Marshal([]string{"имплантация зубов", "уход за зубными имплантами", "протезирование зубов"})
	job, err := queries.CreateJob(ctx, db.CreateJobParams{
		SiteID:          siteID,
		ArticlesCount:   articlesCount,
		StartAfter:      pgtype.Timestamptz{Time: time.Now().Add(-time.Second), Valid: true},
		RequireApproval: requireApproval,
		CustomSeeds:     seedsJSON,
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	return siteID, job
}

// 1. Multi-worker concurrency test (SKIP LOCKED): 6 workers x 6 parallel jobs with -race!
func TestStress_MultiWorkerSkipLockedConcurrency(t *testing.T) {
	pool, queries := openStressDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var jobIDs []int64
	for i := 0; i < 6; i++ {
		_, j := seedSiteAndJob(t, ctx, pool, queries, 1, false)
		jobIDs = append(jobIDs, j.ID)
		time.Sleep(time.Millisecond)
	}

	cfg := makeStressConfig()
	mockLLM := llm.NewLoggingLLM(llm.NewMockLLM(), queries)
	w := New(Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   crawler.New(cfg.Crawler),
		LLM:       mockLLM,
		Embedder:  llm.NewLocalHashEmbedder(),
		Keywords:  keywords.NewMockSource("../../testdata/wordstat_mock.json"),
		QC:        qc.NewChecker(cfg.QC, mockLLM),
		Publisher: publisher.NewWebhookPublisher(cfg.Publisher),
	})

	runCtx, stopWorkers := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for i := 1; i <= 6; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			w.Run(runCtx, id)
		}(i)
	}

	deadline := time.After(15 * time.Second)
	for {
		allDone := true
		for _, id := range jobIDs {
			j, err := queries.GetJob(ctx, id)
			if err != nil {
				t.Fatalf("get job %d: %v", id, err)
			}
			if j.Status == "failed" {
				t.Fatalf("job %d failed unexpectedly: %s", id, j.LastError.String)
			}
			if j.Status != "done" {
				allDone = false
			}
		}
		if allDone {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("timeout waiting for 6 concurrent jobs to finish")
		case <-time.After(100 * time.Millisecond):
		}
	}

	stopWorkers()
	wg.Wait()

	// Verify every job produced exactly 1 checked article (no duplicate work).
	for _, id := range jobIDs {
		arts, err := queries.ListArticlesByJob(ctx, id)
		if err != nil || len(arts) != 1 || arts[0].Status != "checked" {
			t.Fatalf("job %d unexpected articles: err=%v count=%d", id, err, len(arts))
		}
	}
}

// 2. Poison / Bad QC LLM: 1st article fails QC twice (no infinite loop!), 2nd article succeeds!
type flakyQCLLM struct {
	inner    llm.LLM
	genCalls atomic.Int32
	badArtID int64
}

func (f *flakyQCLLM) Generate(ctx context.Context, req llm.GenerateRequest) (llm.GenerateResponse, error) {
	if req.Step == "generate" {
		meta, _ := llm.CallMetaFromContext(ctx)
		if meta.ArticleID != nil && *meta.ArticleID == f.badArtID {
			f.genCalls.Add(1)
			// Return invalid SEO article (no H2, short, missing keyword) to trigger QC failure & 1 retry!
			badJSON, _ := json.Marshal(map[string]string{
				"title":            "Плохая статья",
				"meta_title":       "Плохой заголовок",
				"meta_description": "Коротко",
				"body":             "# Просто заголовок без разделов\n\nСлишком короткий текст без ключевых слов.",
			})
			return llm.GenerateResponse{Text: string(badJSON), Provider: "flaky", Model: "flaky-v1"}, nil
		}
	}
	return f.inner.Generate(ctx, req)
}

func TestStress_QCFailOneRetryNoInfiniteLoopAndIsolation(t *testing.T) {
	pool, queries := openStressDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_, job := seedSiteAndJob(t, ctx, pool, queries, 2, false)
	cfg := makeStressConfig()

	baseMock := llm.NewMockLLM()
	flaky := &flakyQCLLM{inner: baseMock}

	w := New(Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   crawler.New(cfg.Crawler),
		LLM:       flaky,
		Embedder:  llm.NewLocalHashEmbedder(),
		Keywords:  keywords.NewMockSource("../../testdata/wordstat_mock.json"),
		QC:        qc.NewChecker(cfg.QC, flaky),
		Publisher: publisher.NewWebhookPublisher(cfg.Publisher),
	})

	// Drive up to planning first so we know article IDs, then poison article #1 only!
	for _, status := range []string{"pending", "crawling", "collecting_keywords", "planning"} {
		cur, _ := queries.GetJob(ctx, job.ID)
		if err := w.transitionMap[status].StepFunc(llm.WithCallMeta(ctx, job.ID, nil), cur); err != nil {
			t.Fatalf("step %s failed: %v", status, err)
		}
		_ = queries.UpdateJobStatus(ctx, db.UpdateJobStatusParams{ID: job.ID, Status: w.transitionMap[status].NextStatus})
	}

	arts, _ := queries.ListArticlesByJob(ctx, job.ID)
	if len(arts) != 2 {
		t.Fatalf("expected 2 planned articles, got %d", len(arts))
	}
	flaky.badArtID = arts[0].ID

	// Run generating step!
	cur, _ := queries.GetJob(ctx, job.ID)
	if err := w.stepGenerating(llm.WithCallMeta(ctx, job.ID, nil), cur); err != nil {
		t.Fatalf("stepGenerating should isolate single article QC failure, got err: %v", err)
	}

	after, _ := queries.ListArticlesByJob(ctx, job.ID)
	if after[0].Status != "failed" {
		t.Errorf("poisoned article %d expected status=failed, got %q", after[0].ID, after[0].Status)
	}
	if flaky.genCalls.Load() != 2 {
		t.Errorf("expected exactly 2 generate calls (1 initial + 1 QC retry), got %d", flaky.genCalls.Load())
	}
	if after[1].Status != "checked" {
		t.Errorf("sibling article %d should still succeed (checked), got %q", after[1].ID, after[1].Status)
	}

	// Verify snapshots were saved for the failed/retried article too!
	vers, _ := queries.ListArticleVersions(ctx, after[0].ID)
	if len(vers) < 2 {
		t.Errorf("expected >= 2 snapshots saved during QC retry, got %d", len(vers))
	}
}

// 3. Mid-flight cancellation: slow LLM gets aborted via cancel watcher and job stays cancelled!
type slowLLM struct{}

func (s slowLLM) Generate(ctx context.Context, _ llm.GenerateRequest) (llm.GenerateResponse, error) {
	select {
	case <-time.After(15 * time.Second):
		return llm.GenerateResponse{Text: `{"seeds":["test"]}`, Provider: "slow", Model: "slow"}, nil
	case <-ctx.Done():
		return llm.GenerateResponse{}, ctx.Err()
	}
}

func TestStress_MidFlightCancellationAbortsWorker(t *testing.T) {
	pool, queries := openStressDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, job := seedSiteAndJob(t, ctx, pool, queries, 1, false)
	// Move directly to collecting_keywords with custom_seeds cleared so it hits slowLLM
	_, _ = pool.Exec(ctx, "UPDATE jobs SET status = 'collecting_keywords', custom_seeds = NULL WHERE id = $1", job.ID)

	cfg := makeStressConfig()
	w := New(Deps{
		Pool:     pool,
		Queries:  queries,
		Config:   cfg,
		Crawler:  crawler.New(cfg.Crawler),
		LLM:      slowLLM{},
		Embedder: llm.NewLocalHashEmbedder(),
		Keywords: keywords.NewMockSource("../../testdata/wordstat_mock.json"),
	})

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		_, _ = w.processOnce(ctx)
	}()

	// Let worker claim the job and enter slowLLM, then cancel it externally!
	time.Sleep(300 * time.Millisecond)
	if _, err := queries.CancelJob(ctx, job.ID); err != nil {
		t.Fatalf("CancelJob failed: %v", err)
	}

	select {
	case <-doneCh:
	case <-time.After(6 * time.Second):
		t.Fatal("worker did not abort within 6s after job cancellation!")
	}

	finalJob, _ := queries.GetJob(ctx, job.ID)
	if finalJob.Status != "cancelled" {
		t.Fatalf("expected job to stay cancelled, got %q", finalJob.Status)
	}
}

// 4. Approval pause (require_approval=true) + partial approval!
func TestStress_ApprovalPauseAndPartialSelection(t *testing.T) {
	pool, queries := openStressDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, job := seedSiteAndJob(t, ctx, pool, queries, 3, true)
	cfg := makeStressConfig()
	mockLLM := llm.NewMockLLM()

	w := New(Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   crawler.New(cfg.Crawler),
		LLM:       mockLLM,
		Embedder:  llm.NewLocalHashEmbedder(),
		Keywords:  keywords.NewMockSource("../../testdata/wordstat_mock.json"),
		QC:        qc.NewChecker(cfg.QC, mockLLM),
		Publisher: publisher.NewWebhookPublisher(cfg.Publisher),
	})

	// Process 4 steps: pending -> crawling -> collecting_keywords -> planning -> awaiting_approval!
	for i := 0; i < 6; i++ {
		processed, err := w.processOnce(ctx)
		if err != nil {
			t.Fatalf("processOnce: %v", err)
		}
		cur, _ := queries.GetJob(ctx, job.ID)
		if cur.Status == "awaiting_approval" {
			break
		}
		if !processed {
			break
		}
	}

	paused, _ := queries.GetJob(ctx, job.ID)
	if paused.Status != "awaiting_approval" {
		t.Fatalf("expected job to pause at awaiting_approval, got %q", paused.Status)
	}

	// Worker MUST NOT claim an awaiting_approval job!
	if processed, _ := w.processOnce(ctx); processed {
		// Could have claimed another test job only if present, verify ours didn't move
		still, _ := queries.GetJob(ctx, job.ID)
		if still.Status != "awaiting_approval" {
			t.Fatalf("worker illegally advanced awaiting_approval job to %q", still.Status)
		}
	}

	// Cancel 2 articles, approve job -> only 1 article should be generated!
	arts, _ := queries.ListArticlesByJob(ctx, job.ID)
	if len(arts) < 2 {
		t.Fatalf("expected >= 2 planned articles, got %d", len(arts))
	}
	for _, a := range arts[1:] {
		_ = queries.UpdateArticleStatus(ctx, db.UpdateArticleStatusParams{ID: a.ID, Status: "cancelled"})
	}
	if _, err := queries.ApproveJob(ctx, job.ID); err != nil {
		t.Fatalf("ApproveJob: %v", err)
	}

	// Run generating step to completion!
	cur, _ := queries.GetJob(ctx, job.ID)
	if err := w.stepGenerating(llm.WithCallMeta(ctx, job.ID, nil), cur); err != nil {
		t.Fatalf("stepGenerating: %v", err)
	}
	_ = queries.UpdateJobStatus(ctx, db.UpdateJobStatusParams{ID: job.ID, Status: "done"})

	finalArts, _ := queries.ListArticlesByJob(ctx, job.ID)
	if finalArts[0].Status != "checked" {
		t.Errorf("approved article expected checked, got %q", finalArts[0].Status)
	}
	for _, a := range finalArts[1:] {
		if a.Status != "cancelled" {
			t.Errorf("unapproved article %d expected cancelled, got %q", a.ID, a.Status)
		}
	}
}
