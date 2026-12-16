package llm

import (
	"fmt"
	"log/slog"
	"strings"

	"writing-block/internal/config"
	"writing-block/internal/db"
)

// NewFromConfig builds the configured LLM chain (providers -> retry -> fallback -> logging -> budget)
// and an Embedder with automatic fallback.
func NewFromConfig(cfg config.LLMConfig, queries *db.Queries) (LLM, Embedder, error) {
	ollama := NewOllamaProvider(
		cfg.OllamaBaseURL,
		cfg.OllamaModel,
		cfg.OllamaCheapModel,
		cfg.OllamaEmbedModel,
		cfg.RequestTimeout,
	)

	var openai *OpenAIProvider
	if strings.TrimSpace(cfg.OpenAIAPIKey) != "" {
		openai = NewOpenAIProvider(
			cfg.OpenAIBaseURL,
			cfg.OpenAIAPIKey,
			cfg.OpenAIModel,
			cfg.OpenAICheapModel,
			cfg.OpenAIEmbedModel,
			cfg.OpenAIInputPricePer1M,
			cfg.OpenAIOutputPricePer1M,
			cfg.RequestTimeout,
		).WithReasoning(cfg.OpenAIReasoningEffort, cfg.OpenAIReasoningMaxTokens)
	}

	codex := NewCodexCLIProvider(cfg.CodexBin, cfg.CodexModel, cfg.RequestTimeout)
	mock := NewMockLLM()

	buildProvider := func(name string) (LLM, error) {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "ollama":
			return ollama, nil
		case "openai":
			if openai == nil {
				return nil, fmt.Errorf("openai provider requested but OPENAI_API_KEY is empty")
			}
			return openai, nil
		case "codex_cli", "codex":
			return codex, nil
		case "mock":
			return mock, nil
		default:
			return nil, fmt.Errorf("unknown llm provider: %q", name)
		}
	}

	primary, err := buildProvider(cfg.Provider)
	if err != nil {
		return nil, nil, err
	}

	chain := []LLM{NewRetryLLM(primary, cfg.MaxRetries, cfg.RetryBaseDelay)}
	for _, fbName := range cfg.FallbackList() {
		if fbName == strings.ToLower(strings.TrimSpace(cfg.Provider)) {
			continue
		}
		fb, err := buildProvider(fbName)
		if err != nil {
			slog.Warn("skipping unconfigured fallback llm provider", "provider", fbName, "error", err)
			continue
		}
		chain = append(chain, NewRetryLLM(fb, cfg.MaxRetries, cfg.RetryBaseDelay))
	}

	var defaultChain LLM
	if len(chain) == 1 {
		defaultChain = chain[0]
	} else {
		defaultChain = NewFallbackLLM(chain...)
	}

	registry := map[string]LLM{
		"ollama":    NewRetryLLM(ollama, cfg.MaxRetries, cfg.RetryBaseDelay),
		"codex_cli": NewRetryLLM(codex, cfg.MaxRetries, cfg.RetryBaseDelay),
		"mock":      mock,
	}
	if openai != nil {
		registry["openai"] = NewRetryLLM(openai, cfg.MaxRetries, cfg.RetryBaseDelay)
	}

	var core LLM = NewRouterLLM(defaultChain, registry)

	if queries != nil {
		core = NewLoggingLLM(core, queries)
		core = NewBudgetLLM(core, queries, cfg.JobBudgetUSD, cfg.DailyBudgetUSD)
	}

	embedder := buildEmbedder(cfg, ollama, openai)
	return core, embedder, nil
}

// NewEmbedderFromConfig builds the exact same Embedder chain used by the worker so
// API endpoints (such as SubmitDraft) write vectors into the same embedding space.
func NewEmbedderFromConfig(cfg config.LLMConfig) Embedder {
	ollama := NewOllamaProvider(
		cfg.OllamaBaseURL,
		cfg.OllamaModel,
		cfg.OllamaCheapModel,
		cfg.OllamaEmbedModel,
		cfg.RequestTimeout,
	)
	var openai *OpenAIProvider
	if strings.TrimSpace(cfg.OpenAIAPIKey) != "" {
		openai = NewOpenAIProvider(
			cfg.OpenAIBaseURL,
			cfg.OpenAIAPIKey,
			cfg.OpenAIModel,
			cfg.OpenAICheapModel,
			cfg.OpenAIEmbedModel,
			cfg.OpenAIInputPricePer1M,
			cfg.OpenAIOutputPricePer1M,
			cfg.RequestTimeout,
		)
	}
	return buildEmbedder(cfg, ollama, openai)
}

func buildEmbedder(cfg config.LLMConfig, ollama *OllamaProvider, openai *OpenAIProvider) Embedder {
	localHash := NewLocalHashEmbedder()
	switch strings.ToLower(strings.TrimSpace(cfg.EmbedProvider)) {
	case "ollama":
		return NewFallbackEmbedder(ollama, localHash)
	case "openai":
		if openai != nil {
			return NewFallbackEmbedder(openai, localHash)
		}
		return localHash
	case "local_hash", "local":
		return localHash
	default: // "auto"
		if strings.EqualFold(cfg.Provider, "mock") {
			return localHash
		} else if strings.EqualFold(cfg.Provider, "openai") && openai != nil {
			return NewFallbackEmbedder(openai, ollama, localHash)
		}
		return NewFallbackEmbedder(ollama, openai, localHash)
	}
}
