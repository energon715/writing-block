package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/crawler"
	"unblo-service/internal/db"
	"unblo-service/internal/keywords"
	"unblo-service/internal/llm"
	"unblo-service/internal/publisher"
	"unblo-service/internal/qc"
	"unblo-service/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load error", "error", err)
		os.Exit(1)
	}
	config.InitLogger(cfg.Env)

	if config.IsProduction(cfg.Env) &&
		(cfg.Services.CrawlerGRPCAddr != "" || cfg.Services.KeywordsGRPCAddr != "") &&
		strings.TrimSpace(cfg.Services.InternalAuthToken) == "" {
		slog.Error("INTERNAL_AUTH_TOKEN is required in production when calling remote gRPC services")
		os.Exit(1)
	}

	pool, err := config.NewPGXPool(ctx, cfg.DB)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	queries := db.New(pool)

	llmClient, embedder, err := llm.NewFromConfig(cfg.LLM, queries)
	if err != nil {
		slog.Error("failed to initialize llm", "error", err)
		os.Exit(1)
	}

	var (
		siteCrawler crawler.SiteCrawler
		crawlerMode = "in-process"
	)
	if cfg.Services.CrawlerGRPCAddr != "" {
		grpcCrawler, err := crawler.NewGRPCClient(
			cfg.Services.CrawlerGRPCAddr,
			cfg.Services.InternalAuthToken,
			cfg.Crawler.MaxPages,
			cfg.Services.CrawlCallTimeout,
			cfg.Services.MaxRetries,
		)
		if err != nil {
			slog.Error("failed to initialize crawler grpc client", "addr", cfg.Services.CrawlerGRPCAddr, "error", err)
			os.Exit(1)
		}
		defer grpcCrawler.Close()
		siteCrawler = grpcCrawler
		crawlerMode = "grpc:" + cfg.Services.CrawlerGRPCAddr
	} else {
		siteCrawler = crawler.New(cfg.Crawler)
	}

	var (
		kwSource     keywords.KeywordSource
		keywordsMode = "in-process:" + cfg.Keywords.Source
	)
	if cfg.Services.KeywordsGRPCAddr != "" {
		grpcKW, err := keywords.NewGRPCClient(
			cfg.Services.KeywordsGRPCAddr,
			cfg.Services.InternalAuthToken,
			cfg.Services.KeywordsCallTimeout,
			cfg.Services.MaxRetries,
		)
		if err != nil {
			slog.Error("failed to initialize keywords grpc client", "addr", cfg.Services.KeywordsGRPCAddr, "error", err)
			os.Exit(1)
		}
		defer grpcKW.Close()
		kwSource = grpcKW
		keywordsMode = "grpc:" + cfg.Services.KeywordsGRPCAddr
	} else {
		var err error
		kwSource, err = keywords.NewFromConfig(cfg.Keywords, queries)
		if err != nil {
			slog.Error("failed to initialize keyword source", "error", err)
			os.Exit(1)
		}
	}

	w := worker.New(worker.Deps{
		Pool:      pool,
		Queries:   queries,
		Config:    cfg,
		Crawler:   siteCrawler,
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
		"crawler", crawlerMode,
		"keywords", keywordsMode,
	)

	var healthSrv *http.Server
	if addr := strings.TrimSpace(cfg.Worker.HealthAddr); addr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			pCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			w.Header().Set("Content-Type", "application/json")
			if err := pool.Ping(pCtx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"degraded","service":"worker"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok","service":"worker"}`))
		})
		healthSrv = &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 3 * time.Second,
		}
		go func() {
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("worker health server failed", "addr", addr, "error", err)
			}
		}()
	}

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
	if healthSrv != nil {
		hCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = healthSrv.Shutdown(hCtx)
		cancel()
	}
	wg.Wait()
	slog.Info("all workers stopped gracefully")
}
