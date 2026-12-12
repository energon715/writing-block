package httpapi

import (
	"math"
	"net/http"
	"strings"

	"writing-block/internal/config"
	"writing-block/internal/db"
)

type StatsHandler struct {
	queries *db.Queries
	cfg     *config.Config
}

func NewStatsHandler(queries *db.Queries, cfg *config.Config) *StatsHandler {
	return &StatsHandler{queries: queries, cfg: cfg}
}

func (h *StatsHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.queries.GetGlobalStats(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "stats query error")
		return
	}

	availableProviders := []map[string]any{
		{
			"id":          "ollama",
			"name":        "Local Ollama",
			"model":       h.cfg.LLM.OllamaModel,
			"cheap_model": h.cfg.LLM.OllamaCheapModel,
			"configured":  true,
		},
		{
			"id":          "openai",
			"name":        "External API (OpenAI / OpenRouter)",
			"base_url":    h.cfg.LLM.OpenAIBaseURL,
			"model":       h.cfg.LLM.OpenAIModel,
			"cheap_model": h.cfg.LLM.OpenAICheapModel,
			"configured":  strings.TrimSpace(h.cfg.LLM.OpenAIAPIKey) != "",
		},
		{
			"id":         "codex_cli",
			"name":       "Codex CLI",
			"model":      h.cfg.LLM.CodexModel,
			"configured": true,
		},
		{
			"id":         "mock",
			"name":       "Mock LLM (Testing)",
			"model":      "mock-v1",
			"configured": true,
		},
	}

	RespondJSON(w, http.StatusOK, map[string]any{
		"total_jobs":         stats.TotalJobs,
		"active_jobs":        stats.ActiveJobs,
		"done_jobs":          stats.DoneJobs,
		"completed_articles": stats.CompletedArticles,
		"total_cost_usd":     math.Round(stats.TotalCostUsd*1000000) / 1000000,
		"daily_cost_usd":     math.Round(stats.DailyCostUsd*1000000) / 1000000,
		"daily_budget_usd":   h.cfg.LLM.DailyBudgetUSD,
		"job_budget_usd":     h.cfg.LLM.JobBudgetUSD,
		"max_active_jobs":    h.cfg.Security.MaxActiveJobs,
		"default_provider":   h.cfg.LLM.Provider,
		"fallback_providers": h.cfg.LLM.FallbackList(),
		"keywords_source":    h.cfg.Keywords.Source,
		"webhook_enabled":    strings.TrimSpace(h.cfg.Publisher.WebhookURL) != "",
		"providers":          availableProviders,
	})
}
