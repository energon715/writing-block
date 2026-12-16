package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"unblo-service/internal/config"
	"unblo-service/internal/crawler"
	crawlerv1 "unblo-service/internal/gen/crawler/v1"
	"unblo-service/internal/grpckit"

	"google.golang.org/grpc"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadCrawlerService()
	if err != nil {
		slog.Error("crawler config load error", "error", err)
		os.Exit(1)
	}
	config.InitLogger(cfg.Env)

	if config.IsProduction(cfg.Env) && cfg.InternalAuthToken == "" {
		slog.Error("INTERNAL_AUTH_TOKEN is required when APP_ENV=production")
		os.Exit(1)
	}

	const maxMsgBytes = 16 * 1024 * 1024
	srv, hs := grpckit.NewServer(
		crawler.ServiceName,
		cfg.InternalAuthToken,
		grpc.MaxSendMsgSize(maxMsgBytes),
		grpc.MaxRecvMsgSize(maxMsgBytes),
	)
	crawlerv1.RegisterCrawlerServiceServer(srv, crawler.NewGRPCServer(crawler.New(cfg.Crawler)))

	slog.Info("crawler service configured",
		"max_pages", cfg.Crawler.MaxPages,
		"rate_limit", cfg.Crawler.RateLimitPerSec,
		"auth_enabled", cfg.InternalAuthToken != "",
	)

	if err := grpckit.Serve(ctx, crawler.ServiceName, cfg.GRPCAddr, cfg.HealthAddr, srv, hs); err != nil {
		slog.Error("crawler service failed", "error", err)
		os.Exit(1)
	}
}
