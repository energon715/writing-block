package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAIProvider supports OpenAI and any OpenAI-compatible API
// (OpenRouter, DeepSeek, Groq, Gemini OpenAI endpoint, vLLM, LM Studio).
type OpenAIProvider struct {
	baseURL            string
	apiKey             string
	model              string
	cheapModel         string
	embedModel         string
	inputPricePer1M    float64
	outputPricePer1M   float64
	reasoningEffort    string
	reasoningMaxTokens int
	client             *http.Client
}

func NewOpenAIProvider(
	baseURL, apiKey, model, cheapModel, embedModel string,
	inputPricePer1M, outputPricePer1M float64,
	timeout time.Duration,
) *OpenAIProvider {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if model == "" {
		model = "gpt-4o-mini"
	}
	if cheapModel == "" {
		cheapModel = model
	}
	if embedModel == "" {
		embedModel = "text-embedding-3-small"
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &OpenAIProvider{
		baseURL:          strings.TrimRight(baseURL, "/"),
		apiKey:           apiKey,
		model:            model,
		cheapModel:       cheapModel,
		embedModel:       embedModel,
		inputPricePer1M:  inputPricePer1M,
		outputPricePer1M: outputPricePer1M,
		client:           &http.Client{Timeout: timeout},
	}
}

// WithReasoning configures optional reasoning effort and minimum max_tokens for
// reasoning-capable models (e.g. o3, deepseek-r1, qwq) without inflating limits for standard models.
func (p *OpenAIProvider) WithReasoning(effort string, minMaxTokens int) *OpenAIProvider {
	p.reasoningEffort = strings.TrimSpace(effort)
	p.reasoningMaxTokens = minMaxTokens
	return p
}

func isReasoningModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(m, "deepseek-r1") ||
		strings.Contains(m, "/r1") ||
		strings.Contains(m, "qwq") ||
		strings.Contains(m, "muse-ember") ||
		strings.Contains(m, "/o1") ||
		strings.Contains(m, "/o3") ||
		strings.Contains(m, "/o4-mini") ||
		strings.HasPrefix(m, "o1-") ||
		strings.HasPrefix(m, "o3-") ||
		strings.HasPrefix(m, "o4-mini") ||
		strings.Contains(m, "thinking")
}

type openAIChatRequest struct {
	Model          string            `json:"model"`
	Messages       []Message         `json:"messages"`
	MaxTokens      int               `json:"max_tokens,omitempty"`
	Temperature    *float64          `json:"temperature,omitempty"`
	ResponseFormat *openAIRespFormat `json:"response_format,omitempty"`
	Reasoning      *openAIReasoning  `json:"reasoning,omitempty"`
}

type openAIReasoning struct {
	Effort string `json:"effort"`
}

type openAIRespFormat struct {
	Type string `json:"type"`
}

type openAIChatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string  `json:"finish_reason"`
		Message      Message `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int      `json:"prompt_tokens"`
		CompletionTokens int      `json:"completion_tokens"`
		Cost             *float64 `json:"cost,omitempty"` // populated by OpenRouter when available
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func (p *OpenAIProvider) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if p.apiKey == "" {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   "OPENAI_API_KEY is not configured",
			Temporary: false,
		}
	}

	start := time.Now()
	model := req.Model
	if model == "" {
		if req.Cheap {
			model = p.cheapModel
		} else {
			model = p.model
		}
	}

	msgs := make([]Message, 0, len(req.Messages)+1)
	if req.SystemPrompt != "" {
		msgs = append(msgs, Message{Role: "system", Content: req.SystemPrompt})
	}
	msgs = append(msgs, req.Messages...)

	maxTok := req.MaxTokens
	reasoningModel := isReasoningModel(model)
	isOpenRouter := strings.Contains(p.baseURL, "openrouter.ai")
	if reasoningModel && maxTok > 0 {
		floor := p.reasoningMaxTokens
		if floor <= 0 && req.Step == "generate" {
			floor = 8192
		}
		if floor > 0 && maxTok < floor {
			maxTok = floor
		}
	}

	payload := openAIChatRequest{
		Model:     model,
		Messages:  msgs,
		MaxTokens: maxTok,
	}
	if isOpenRouter {
		effort := p.reasoningEffort
		if effort == "" && reasoningModel {
			effort = "low"
		}
		if effort != "" {
			payload.Reasoning = &openAIReasoning{Effort: effort}
		}
	}
	if req.Temperature > 0 {
		t := req.Temperature
		payload.Temperature = &t
	}
	if req.JSONMode && !strings.HasSuffix(strings.ToLower(model), ":free") {
		payload.ResponseFormat = &openAIRespFormat{Type: "json_object"}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return GenerateResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return GenerateResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("HTTP-Referer", "https://unblo.local")
	httpReq.Header.Set("X-Title", "Unblo")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   "http request failed",
			Temporary: true,
			Err:       err,
		}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   "read response failed",
			Temporary: true,
			Err:       err,
		}
	}

	if resp.StatusCode >= 400 {
		temp := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return GenerateResponse{}, &ProviderError{
			Provider:   "openai",
			StatusCode: resp.StatusCode,
			Message:    strings.TrimSpace(string(respBody)),
			Temporary:  temp,
		}
	}

	var parsed openAIChatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   "invalid json response",
			Temporary: true,
			Err:       err,
		}
	}
	if parsed.Error != nil {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   parsed.Error.Message,
			Temporary: false,
		}
	}
	if len(parsed.Choices) == 0 {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   "empty choices returned",
			Temporary: true,
		}
	}
	if strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return GenerateResponse{}, &ProviderError{
			Provider:  "openai",
			Message:   fmt.Sprintf("empty message content (finish_reason=%s)", parsed.Choices[0].FinishReason),
			Temporary: true,
		}
	}

	var costUSD float64
	switch {
	case parsed.Usage.Cost != nil && *parsed.Usage.Cost >= 0:
		costUSD = *parsed.Usage.Cost
	case strings.HasSuffix(strings.ToLower(model), ":free") || strings.HasSuffix(strings.ToLower(parsed.Model), ":free"):
		costUSD = 0
	default:
		costUSD = (float64(parsed.Usage.PromptTokens)/1_000_000.0)*p.inputPricePer1M +
			(float64(parsed.Usage.CompletionTokens)/1_000_000.0)*p.outputPricePer1M
	}

	usedModel := parsed.Model
	if usedModel == "" {
		usedModel = model
	}

	return GenerateResponse{
		Text:             parsed.Choices[0].Message.Content,
		Provider:         "openai",
		Model:            usedModel,
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
		CostUSD:          costUSD,
		Duration:         time.Since(start),
	}, nil
}

type openAIEmbedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type openAIEmbedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

func (p *OpenAIProvider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if p.apiKey == "" {
		return nil, &ProviderError{Provider: "openai", Message: "OPENAI_API_KEY is not configured", Temporary: false}
	}

	payload := openAIEmbedRequest{
		Model: p.embedModel,
		Input: texts,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/embeddings", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("HTTP-Referer", "https://writing-block.local")
	httpReq.Header.Set("X-Title", "Writing Block")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, &ProviderError{Provider: "openai", Message: "embed request failed", Temporary: true, Err: err}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, &ProviderError{
			Provider:   "openai",
			StatusCode: resp.StatusCode,
			Message:    strings.TrimSpace(string(respBody)),
			Temporary:  resp.StatusCode >= 500 || resp.StatusCode == 429,
		}
	}

	var parsed openAIEmbedResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("openai embed decode error: %w", err)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("openai embed count mismatch: got %d, want %d", len(parsed.Data), len(texts))
	}

	out := make([][]float32, len(texts))
	for _, item := range parsed.Data {
		if item.Index >= 0 && item.Index < len(out) {
			out[item.Index] = NormalizeVectorDim(item.Embedding, VectorDimensions)
		}
	}
	return out, nil
}
