package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"writing-block/internal/config"
	"writing-block/internal/crawler"
	"writing-block/internal/db"
	"writing-block/internal/keywords"
	"writing-block/internal/llm"
	"writing-block/internal/publisher"
	"writing-block/internal/qc"
	"writing-block/internal/worker"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load error", "error", err)
		os.Exit(1)
	}

	pool, err := pgxpool.New(ctx, cfg.DB.URL)
	if err != nil {
		slog.Error("pgx pool create error", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}

	queries := db.New(pool)

	llmClient, embedder, err := llm.NewFromConfig(cfg.LLM, queries)
	if err != nil {
		slog.Error("failed to initialize llm", "error", err)
		os.Exit(1)
	}

	kwSource, err := keywords.NewFromConfig(cfg.Keywords, queries)
	if err != nil {
		slog.Error("failed to initialize keyword source", "error", err)
		os.Exit(1)
	}

	w := worker.New(worker.Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   crawler.New(cfg.Crawler),
		LLM:       llmClient,
		Embedder:  embedder,
		Keywords:  kwSource,
		QC:        qc.NewChecker(cfg.QC, llmClient),
		Publisher: publisher.NewWebhookPublisher(cfg.Publisher),
	})

	concurrency := cfg.Worker.GoroutineNumber
	if concurrency <= 0 {
		concurrency = 1
	}

	slog.Info("starting worker pool",
		"concurrency", concurrency,
		"llm_provider", cfg.LLM.Provider,
		"llm_fallbacks", cfg.LLM.FallbackProviders,
		"keywords_source", cfg.Keywords.Source,
	)

	var wg sync.WaitGroup
	for i := 1; i <= concurrency; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			w.Run(ctx, id)
		}(i)
	}

	<-ctx.Done()
	slog.Info("shutting down workers...")
	wg.Wait()
	slog.Info("all workers stopped gracefully")
}
