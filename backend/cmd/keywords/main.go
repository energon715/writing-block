package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"unblo-service/internal/config"
	keywordsv1 "unblo-service/internal/gen/keywords/v1"
	"unblo-service/internal/grpckit"
	"unblo-service/internal/keywords"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadKeywordsService()
	if err != nil {
		slog.Error("keywords config load error", "error", err)
		os.Exit(1)
	}
	config.InitLogger(cfg.Env)

	if config.IsProduction(cfg.Env) && cfg.InternalAuthToken == "" {
		slog.Error("INTERNAL_AUTH_TOKEN is required when APP_ENV=production")
		os.Exit(1)
	}

	// Standalone keywords-svc owns its own TTL cache file so it does not share
	// the core Postgres database.
	cache, err := keywords.NewFileCache(cfg.Keywords.CacheFilePath)
	if err != nil {
		slog.Error("failed to initialize keywords cache", "path", cfg.Keywords.CacheFilePath, "error", err)
		os.Exit(1)
	}
	ttl := time.Duration(cfg.Keywords.CacheTTLHours) * time.Hour
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	cache.SetTTL(ttl)

	src, err := keywords.NewFromConfig(cfg.Keywords, cache)
	if err != nil {
		slog.Error("failed to initialize keyword source", "error", err)
		os.Exit(1)
	}

	srv, hs := grpckit.NewServer(keywords.ServiceName, cfg.InternalAuthToken)
	keywordsv1.RegisterKeywordsServiceServer(srv, keywords.NewGRPCServer(src, cfg.Keywords.Source))

	slog.Info("keywords service configured",
		"source", cfg.Keywords.Source,
		"cache_file", cfg.Keywords.CacheFilePath,
		"auth_enabled", cfg.InternalAuthToken != "",
	)

	if err := grpckit.Serve(ctx, keywords.ServiceName, cfg.GRPCAddr, cfg.HealthAddr, srv, hs); err != nil {
		slog.Error("keywords service failed", "error", err)
		os.Exit(1)
	}
}
