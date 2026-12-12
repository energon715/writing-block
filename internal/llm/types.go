package llm

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const VectorDimensions = 1536

var ErrBudgetExceeded = &ProviderError{
	Provider:  "budget",
	Message:   "budget exceeded",
	Temporary: false,
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type GenerateRequest struct {
	Step         string
	Cheap        bool   // hint to select provider's cheap/fast model
	Provider     string // optional per-job provider override: ollama | openai | codex_cli | mock
	Model        string // optional explicit model override
	SystemPrompt string
	Messages     []Message
	MaxTokens    int
	Temperature  float64
	JSONMode     bool
}

type GenerateResponse struct {
	Text             string
	Provider         string
	Model            string
	PromptTokens     int
	CompletionTokens int
	CostUSD          float64
	Duration         time.Duration
}

type LLM interface {
	Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
}

type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// ProviderError represents a structured error from an LLM or embedding provider.
type ProviderError struct {
	Provider   string
	StatusCode int
	Message    string
	Temporary  bool
	Err        error
}

func (e *ProviderError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s error (status %d): %s", e.Provider, e.StatusCode, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s error: %s: %v", e.Provider, e.Message, e.Err)
	}
	return fmt.Sprintf("%s error: %s", e.Provider, e.Message)
}

func (e *ProviderError) Unwrap() error {
	return e.Err
}

// IsTemporary returns true if the error is transient and eligible for retry/fallback.
func IsTemporary(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var pe *ProviderError
	if errors.As(err, &pe) {
		return pe.Temporary
	}
	return true
}

// IsPermanent returns true if the error should fail the step/job immediately without retries.
func IsPermanent(err error) bool {
	if err == nil {
		return false
	}
	var pe *ProviderError
	if errors.As(err, &pe) {
		return !pe.Temporary
	}
	return false
}

type callMetaKey struct{}

type CallMeta struct {
	JobID     int64
	ArticleID *int64
}

func WithCallMeta(ctx context.Context, jobID int64, articleID *int64) context.Context {
	return context.WithValue(ctx, callMetaKey{}, CallMeta{
		JobID:     jobID,
		ArticleID: articleID,
	})
}

func CallMetaFromContext(ctx context.Context) (CallMeta, bool) {
	meta, ok := ctx.Value(callMetaKey{}).(CallMeta)
	return meta, ok
}

// ExtractJSON trims markdown code fences and extracts the outermost JSON object or array.
func ExtractJSON(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.IndexByte(s, '\n'); idx != -1 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
		s = strings.TrimSpace(s)
	}

	objStart := strings.IndexByte(s, '{')
	arrStart := strings.IndexByte(s, '[')

	start := -1
	var endChar byte
	if objStart != -1 && (arrStart == -1 || objStart < arrStart) {
		start = objStart
		endChar = '}'
	} else if arrStart != -1 {
		start = arrStart
		endChar = ']'
	}
	if start == -1 {
		return s
	}
	end := strings.LastIndexByte(s, endChar)
	if end <= start {
		return s
	}
	return strings.TrimSpace(s[start : end+1])
}

// NormalizeVectorDim pads shorter vectors with zeros or truncates + re-normalizes longer vectors
// to targetDim so different embedding models remain compatible with vector(1536) in Postgres.
// Zero-padding preserves exact cosine similarity between vectors of the same original dimension.
func NormalizeVectorDim(vec []float32, targetDim int) []float32 {
	out := make([]float32, targetDim)
	if len(vec) == 0 {
		return out
	}
	n := len(vec)
	if n > targetDim {
		n = targetDim
	}
	copy(out, vec[:n])

	var sumSq float64
	for _, v := range out {
		sumSq += float64(v) * float64(v)
	}
	if sumSq > 0 {
		inv := float32(1.0 / math.Sqrt(sumSq))
		for i := range out {
			out[i] *= inv
		}
	}
	return out
}
