package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/crawler"
	"unblo-service/internal/db"
	"unblo-service/internal/grpckit"
	"unblo-service/internal/httpapi"
	"unblo-service/internal/keywords"
	"unblo-service/internal/llm"
	"unblo-service/internal/publisher"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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

	if config.IsProduction(cfg.Env) {
		if cfg.Security.APIKey == "" {
			slog.Warn("API_KEY is empty in production; /api/v1/* endpoints are unauthenticated (set API_KEY before exposing publicly)")
		}
		if cfg.Security.CORSAllowedOrigins == "*" {
			slog.Warn("CORS_ALLOWED_ORIGINS is '*' in production; restrict to your domain before exposing publicly")
		}
	}

	pool, err := config.NewPGXPool(ctx, cfg.DB)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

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

	if cfg.HTTP.SwaggerEnabled {
		r.Get("/openapi.yaml", httpapi.ServeOpenAPI)
		r.Get("/swagger", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
		})
		r.Get("/swagger/*", httpapi.ServeSwaggerUI)
	}

	var crawlerConn, keywordsConn *grpc.ClientConn
	if cfg.Services.CrawlerGRPCAddr != "" {
		if c, err := grpc.NewClient(cfg.Services.CrawlerGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials())); err == nil {
			crawlerConn = c
			defer c.Close()
		}
	}
	if cfg.Services.KeywordsGRPCAddr != "" {
		if c, err := grpc.NewClient(cfg.Services.KeywordsGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials())); err == nil {
			keywordsConn = c
			defer c.Close()
		}
	}

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := pool.Ping(pingCtx); err != nil {
			httpapi.RespondError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}

		httpapi.RespondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Readiness probe checks Postgres and any configured gRPC microservices.
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		checks := map[string]string{}
		ready := true

		if err := pool.Ping(checkCtx); err != nil {
			checks["postgres"] = "error: " + err.Error()
			ready = false
		} else {
			checks["postgres"] = "ok"
		}

		if cfg.Services.CrawlerGRPCAddr != "" {
			if err := grpckit.CheckHealth(checkCtx, crawlerConn, crawler.ServiceName); err != nil {
				checks["crawler"] = "error: " + err.Error()
				ready = false
			} else {
				checks["crawler"] = "ok"
			}
		} else {
			checks["crawler"] = "in-process"
		}

		if cfg.Services.KeywordsGRPCAddr != "" {
			if err := grpckit.CheckHealth(checkCtx, keywordsConn, keywords.ServiceName); err != nil {
				checks["keywords"] = "error: " + err.Error()
				ready = false
			} else {
				checks["keywords"] = "ok"
			}
		} else {
			checks["keywords"] = "in-process"
		}

		code := http.StatusOK
		overall := "ok"
		if !ready {
			code = http.StatusServiceUnavailable
			overall = "degraded"
		}
		httpapi.RespondJSON(w, code, map[string]any{
			"status": overall,
			"checks": checks,
		})
	})

	// Serve built frontend directly when running outside Nginx (dev / single-binary mode).
	distCandidates := []string{"frontend/dist", "../frontend/dist"}
	if cfg.HTTP.FrontendDistDir != "" {
		distCandidates = append([]string{cfg.HTTP.FrontendDistDir}, distCandidates...)
	}
	for _, distDir := range distCandidates {
		indexPath := distDir + "/index.html"
		if _, err := os.Stat(indexPath); err == nil {
			fs := http.FileServer(http.Dir(distDir))
			dir := distDir
			r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
				if _, err := os.Stat(dir + r.URL.Path); err == nil && r.URL.Path != "/" {
					fs.ServeHTTP(w, r)
					return
				}
				http.ServeFile(w, r, indexPath)
			})
			break
		}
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
