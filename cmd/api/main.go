package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"writing-block/internal/config"
	"writing-block/internal/db"
	"writing-block/internal/httpapi"
	"writing-block/internal/llm"
	"writing-block/internal/publisher"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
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

	slog.Info("connected to database")

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	if cfg.Security.TrustProxy {
		r.Use(middleware.RealIP)
	}
	r.Use(httpapi.SecurityHeaders)
	r.Use(httpapi.CORS(cfg.Security.CORSAllowedOrigins))
	r.Use(httpapi.RequestLogger)
	r.Use(middleware.Recoverer)

	queries := db.New(pool)
	jobsHandler := httpapi.NewJobsHandler(pool, queries, cfg)
	articlesHandler := httpapi.NewArticlesHandler(pool, queries).
		WithQCConfig(cfg.QC).
		WithPublisher(publisher.NewWebhookPublisher(cfg.Publisher)).
		WithEmbedder(llm.NewEmbedderFromConfig(cfg.LLM))
	presetsHandler := httpapi.NewPresetsHandler(pool, queries)
	contextsHandler := httpapi.NewContextsHandler(queries)
	statsHandler := httpapi.NewStatsHandler(queries, cfg)
	rateLimiter := httpapi.NewRateLimiter(cfg.Security.WriteRPM, cfg.Security.ReadRPM)
	defer rateLimiter.Close()

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(httpapi.APIKeyAuth(cfg.Security.APIKey))
		r.Use(rateLimiter.Middleware)

		// Dashboard & System stats
		r.Get("/stats", statsHandler.GetStats)

		// Jobs lifecycle, archive, history, logs, export & SSE stream
		r.Get("/jobs", jobsHandler.ListJobs)
		r.Post("/jobs", jobsHandler.CreateJob)
		r.Post("/jobs/archive-completed", jobsHandler.ArchiveCompletedJobs)
		r.Get("/jobs/{id}", jobsHandler.GetJob)
		r.Delete("/jobs/{id}", jobsHandler.DeleteJob)
		r.Post("/jobs/{id}/archive", jobsHandler.ArchiveJob)
		r.Post("/jobs/{id}/unarchive", jobsHandler.UnarchiveJob)
		r.Post("/jobs/{id}/cancel", jobsHandler.CancelJob)
		r.Post("/jobs/{id}/retry", jobsHandler.RetryJob)
		r.Post("/jobs/{id}/approve", jobsHandler.ApproveJob)
		r.Get("/jobs/{id}/events", jobsHandler.ListEvents)
		r.Get("/jobs/{id}/keywords", jobsHandler.ListKeywords)
		r.Get("/jobs/{id}/llm-calls", jobsHandler.ListLLMCalls)
		r.Get("/jobs/{id}/export", jobsHandler.ExportZIP)
		r.Get("/jobs/{id}/stream", jobsHandler.StreamProgress)
		r.Get("/jobs/{id}/articles", articlesHandler.ListByJob)

		// Articles journal (paginated/searchable), detail, snapshots/versions, external drafts & manual regeneration
		r.Get("/articles", articlesHandler.ListJournal)
		r.Get("/articles/{id}", articlesHandler.GetArticle)
		r.Get("/articles/{id}/context", articlesHandler.GetWritingContext)
		r.Put("/articles/{id}/draft", articlesHandler.SubmitDraft)
		r.Get("/articles/{id}/versions", articlesHandler.ListVersions)
		r.Post("/articles/{id}/restore/{version}", articlesHandler.RestoreVersion)
		r.Post("/articles/{id}/regenerate", articlesHandler.Regenerate)

		// Generation Presets (templates of LLM + SEO settings)
		r.Get("/presets", presetsHandler.List)
		r.Post("/presets", presetsHandler.Create)
		r.Put("/presets/{id}", presetsHandler.Update)
		r.Delete("/presets/{id}", presetsHandler.Delete)

		// Model Contexts (brand voice, products, facts, legal disclaimers)
		r.Get("/contexts", contextsHandler.List)
		r.Post("/contexts", contextsHandler.Create)
		r.Put("/contexts/{id}", contextsHandler.Update)
		r.Delete("/contexts/{id}", contextsHandler.Delete)
	})

	r.Get("/openapi.yaml", httpapi.ServeOpenAPI)
	r.Get("/swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
	})
	r.Get("/swagger/*", httpapi.ServeSwaggerUI)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := pool.Ping(pingCtx); err != nil {
			httpapi.RespondError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}

		httpapi.RespondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Serve built frontend (web/dist) directly on "/" if present.
	if _, err := os.Stat("web/dist/index.html"); err == nil {
		fs := http.FileServer(http.Dir("web/dist"))
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			if _, err := os.Stat("web/dist" + r.URL.Path); err == nil && r.URL.Path != "/" {
				fs.ServeHTTP(w, r)
				return
			}
			http.ServeFile(w, r, "web/dist/index.html")
		})
	}

	srv := &http.Server{
		Addr:         ":" + cfg.HTTP.Port,
		Handler:      r,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	go func() {
		slog.Info("server is starting",
			"port", cfg.HTTP.Port,
			"auth_enabled", cfg.Security.APIKey != "",
			"write_rpm", cfg.Security.WriteRPM,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()

	slog.Info("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown failed", "error", err)
	}

	slog.Info("server stopped gracefully")
}
