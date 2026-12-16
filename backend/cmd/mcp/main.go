package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"unblo-service/internal/mcpserver"

	"github.com/joho/godotenv"
)

func main() {
	// Always log to stderr so stdout remains clean JSON-RPC 2.0 for MCP clients.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	_ = godotenv.Load(".env", "../.env")

	apiURL := os.Getenv("UNBLO_API_URL")
	if apiURL == "" {
		port := os.Getenv("HTTP_PORT")
		if port == "" {
			port = "8080"
		}
		apiURL = "http://localhost:" + port
	}

	apiKey := os.Getenv("UNBLO_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("API_KEY")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := mcpserver.New(apiURL, apiKey)
	if err := srv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		slog.Error("mcp server exited with error", "error", err)
		os.Exit(1)
	}
}
