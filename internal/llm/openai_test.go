package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenAIProvider_MaxTokensReasoningAndPricing(t *testing.T) {
	t.Run("standard model keeps exact max_tokens and no reasoning", func(t *testing.T) {
		var got openAIChatRequest
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Errorf("decode request: %v", err)
			}
			_, _ = w.Write([]byte(`{
				"model": "gpt-4o-mini",
				"choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": "ok"}}],
				"usage": {"prompt_tokens": 1000, "completion_tokens": 500, "cost": 0.00042}
			}`))
		}))
		defer srv.Close()

		p := NewOpenAIProvider(srv.URL, "test-key", "gpt-4o-mini", "gpt-4o-mini", "", 10.0, 20.0, 5*time.Second)
		resp, err := p.Generate(context.Background(), GenerateRequest{
			Step:      "classify_intent",
			MaxTokens: 512,
			Messages:  []Message{{Role: "user", Content: "hi"}},
		})
		if err != nil {
			t.Fatalf("Generate failed: %v", err)
		}
		if got.MaxTokens != 512 {
			t.Fatalf("expected max_tokens=512 (not inflated to 16384), got %d", got.MaxTokens)
		}
		if got.Reasoning != nil {
			t.Fatalf("expected nil reasoning for standard model, got %+v", got.Reasoning)
		}
		if resp.CostUSD != 0.00042 {
			t.Fatalf("expected provider-reported cost 0.00042, got %v", resp.CostUSD)
		}
	})

	t.Run("free model reports zero cost when usage.cost omitted", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{
				"model": "meta/muse-ember-1.1:free",
				"choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": "ok"}}],
				"usage": {"prompt_tokens": 10000, "completion_tokens": 5000}
			}`))
		}))
		defer srv.Close()

		p := NewOpenAIProvider(srv.URL, "test-key", "meta/muse-ember-1.1:free", "", "", 0.15, 0.60, 5*time.Second)
		resp, err := p.Generate(context.Background(), GenerateRequest{
			Step:      "generate",
			MaxTokens: 2048,
			Messages:  []Message{{Role: "user", Content: "hi"}},
		})
		if err != nil {
			t.Fatalf("Generate failed: %v", err)
		}
		if resp.CostUSD != 0 {
			t.Fatalf("expected 0 cost for :free model, got %v", resp.CostUSD)
		}
	})
}
