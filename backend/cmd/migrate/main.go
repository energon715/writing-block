package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"time"

	dbfiles "unblo-service/db"
	"unblo-service/internal/config"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("migrate config load error", "error", err)
		os.Exit(1)
	}
	config.InitLogger(cfg.Env)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	sqlDB, err := sql.Open("pgx", cfg.DB.URL)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	if err := sqlDB.PingContext(ctx); err != nil {
		slog.Error("database ping failed", "error", err)
		os.Exit(1)
	}

	goose.SetBaseFS(dbfiles.Migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		slog.Error("failed to set goose dialect", "error", err)
		os.Exit(1)
	}

	before, _ := goose.GetDBVersionContext(ctx, sqlDB)
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		slog.Error("migrations failed", "error", err)
		os.Exit(1)
	}
	after, _ := goose.GetDBVersionContext(ctx, sqlDB)

	slog.Info("database migrations complete", "version_before", before, "version_after", after)
}
