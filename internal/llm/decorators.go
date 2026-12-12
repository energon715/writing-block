package llm

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"writing-block/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// RetryLLM retries transient errors with exponential backoff and jitter.
type RetryLLM struct {
	inner      LLM
	maxRetries int
	baseDelay  time.Duration
}

func NewRetryLLM(inner LLM, maxRetries int, baseDelay time.Duration) *RetryLLM {
	if maxRetries < 0 {
		maxRetries = 0
	}
	if baseDelay <= 0 {
		baseDelay = time.Second
	}
	return &RetryLLM{
		inner:      inner,
		maxRetries: maxRetries,
		baseDelay:  baseDelay,
	}
}

func (r *RetryLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		resp, err := r.inner.Generate(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !IsTemporary(err) || attempt == r.maxRetries {
			return GenerateResponse{}, err
		}

		// Exponential backoff with jitter (50%..100% of delay).
		delay := r.baseDelay << attempt
		jitter := time.Duration(float64(delay) * (0.5 + rand.Float64()*0.5))

		slog.Warn("llm temporary error, retrying",
			"step", req.Step,
			"attempt", attempt+1,
			"delay", jitter,
			"error", err,
		)

		timer := time.NewTimer(jitter)
		select {
		case <-ctx.Done():
			timer.Stop()
			return GenerateResponse{}, ctx.Err()
		case <-timer.C:
		}
	}
	return GenerateResponse{}, lastErr
}

// FallbackLLM tries a list of LLM providers in order if the active provider fails.
type FallbackLLM struct {
	providers []LLM
}

func NewFallbackLLM(providers ...LLM) *FallbackLLM {
	valid := make([]LLM, 0, len(providers))
	for _, p := range providers {
		if p != nil {
			valid = append(valid, p)
		}
	}
	return &FallbackLLM{providers: valid}
}

func (f *FallbackLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if len(f.providers) == 0 {
		return GenerateResponse{}, &ProviderError{
			Provider:  "fallback",
			Message:   "no llm providers configured",
			Temporary: false,
		}
	}

	var lastErr error
	for i, p := range f.providers {
		resp, err := p.Generate(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return GenerateResponse{}, err
		}
		if i+1 < len(f.providers) {
			slog.Warn("llm provider failed, switching to fallback",
				"step", req.Step,
				"provider_index", i,
				"error", err,
			)
		}
	}
	return GenerateResponse{}, lastErr
}

// RouterLLM routes requests with an explicit req.Provider override to that specific provider,
// while falling back to the default (primary + fallback) chain when req.Provider is empty.
type RouterLLM struct {
	defaultLLM LLM
	providers  map[string]LLM
}

func NewRouterLLM(defaultLLM LLM, providers map[string]LLM) *RouterLLM {
	return &RouterLLM{
		defaultLLM: defaultLLM,
		providers:  providers,
	}
}

func (r *RouterLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if name := strings.ToLower(strings.TrimSpace(req.Provider)); name != "" {
		if p, ok := r.providers[name]; ok {
			return p.Generate(ctx, req)
		}
		return GenerateResponse{}, &ProviderError{
			Provider:  name,
			Message:   fmt.Sprintf("requested llm provider %q is not configured", name),
			Temporary: false,
		}
	}
	return r.defaultLLM.Generate(ctx, req)
}

// CostChecker provides current job and global daily spend in USD.
type CostChecker interface {
	GetJobTotalCostUSD(ctx context.Context, jobID int64) (float64, error)
	GetDailyTotalCostUSD(ctx context.Context) (float64, error)
}

// BudgetLLM enforces per-job and global 24h USD budgets before invoking the underlying LLM.
type BudgetLLM struct {
	inner          LLM
	checker        CostChecker
	budgetUSD      float64
	dailyBudgetUSD float64
}

func NewBudgetLLM(inner LLM, checker CostChecker, budgetUSD, dailyBudgetUSD float64) *BudgetLLM {
	return &BudgetLLM{
		inner:          inner,
		checker:        checker,
		budgetUSD:      budgetUSD,
		dailyBudgetUSD: dailyBudgetUSD,
	}
}

func (b *BudgetLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if b.checker != nil {
		if b.dailyBudgetUSD > 0 {
			dailySpent, err := b.checker.GetDailyTotalCostUSD(ctx)
			if err != nil {
				return GenerateResponse{}, fmt.Errorf("check daily budget: %w", err)
			}
			if dailySpent >= b.dailyBudgetUSD {
				return GenerateResponse{}, fmt.Errorf("%w: daily spend $%.4f >= limit $%.4f", ErrBudgetExceeded, dailySpent, b.dailyBudgetUSD)
			}
		}

		if b.budgetUSD > 0 {
			if meta, ok := CallMetaFromContext(ctx); ok && meta.JobID > 0 {
				spent, err := b.checker.GetJobTotalCostUSD(ctx, meta.JobID)
				if err != nil {
					return GenerateResponse{}, fmt.Errorf("check job budget: %w", err)
				}
				if spent >= b.budgetUSD {
					return GenerateResponse{}, fmt.Errorf("%w: spent $%.4f >= limit $%.4f", ErrBudgetExceeded, spent, b.budgetUSD)
				}
			}
		}
	}
	return b.inner.Generate(ctx, req)
}

// CallLogger persists LLM invocation logs.
type CallLogger interface {
	CreateLLMCall(ctx context.Context, arg db.CreateLLMCallParams) (db.LlmCall, error)
}

// LoggingLLM records every LLM invocation (prompt, response, tokens, cost, duration, error) into Postgres.
type LoggingLLM struct {
	inner  LLM
	logger CallLogger
}

func NewLoggingLLM(inner LLM, logger CallLogger) *LoggingLLM {
	return &LoggingLLM{
		inner:  inner,
		logger: logger,
	}
}

func (l *LoggingLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	start := time.Now()
	resp, err := l.inner.Generate(ctx, req)
	elapsed := time.Since(start)

	meta, hasMeta := CallMetaFromContext(ctx)
	if !hasMeta || meta.JobID <= 0 || l.logger == nil {
		return resp, err
	}

	var promptBuf strings.Builder
	if req.SystemPrompt != "" {
		promptBuf.WriteString("[system]\n")
		promptBuf.WriteString(req.SystemPrompt)
		promptBuf.WriteString("\n")
	}
	for _, m := range req.Messages {
		promptBuf.WriteString("[")
		promptBuf.WriteString(m.Role)
		promptBuf.WriteString("]\n")
		promptBuf.WriteString(m.Content)
		promptBuf.WriteString("\n")
	}

	params := db.CreateLLMCallParams{
		JobID:      meta.JobID,
		Step:       req.Step,
		Provider:   resp.Provider,
		Model:      resp.Model,
		Prompt:     promptBuf.String(),
		DurationMs: pgtype.Int4{Int32: int32(elapsed.Milliseconds()), Valid: true},
	}
	if params.Step == "" {
		params.Step = "generate"
	}
	if params.Provider == "" {
		params.Provider = "unknown"
	}
	if params.Model == "" {
		params.Model = "unknown"
	}
	if meta.ArticleID != nil && *meta.ArticleID > 0 {
		params.ArticleID = pgtype.Int8{Int64: *meta.ArticleID, Valid: true}
	}

	if err != nil {
		params.Error = pgtype.Text{String: err.Error(), Valid: true}
	} else {
		params.Response = pgtype.Text{String: resp.Text, Valid: true}
		params.PromptTokens = pgtype.Int4{Int32: int32(resp.PromptTokens), Valid: true}
		params.CompletionTokens = pgtype.Int4{Int32: int32(resp.CompletionTokens), Valid: true}
		var cost pgtype.Numeric
		_ = cost.Scan(fmt.Sprintf("%.6f", resp.CostUSD))
		params.CostUsd = cost
	}

	if _, logErr := l.logger.CreateLLMCall(ctx, params); logErr != nil {
		slog.Error("failed to record llm_call", "job_id", meta.JobID, "step", req.Step, "error", logErr)
	}

	return resp, err
}
