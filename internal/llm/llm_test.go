package llm

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubLLM struct {
	calls int
	fn    func(call int) (GenerateResponse, error)
}

func (s *stubLLM) Generate(_ context.Context, _ GenerateRequest) (GenerateResponse, error) {
	s.calls++
	return s.fn(s.calls)
}

type stubCostChecker struct {
	spent      float64
	dailySpent float64
}

func (s stubCostChecker) GetJobTotalCostUSD(_ context.Context, _ int64) (float64, error) {
	return s.spent, nil
}

func (s stubCostChecker) GetDailyTotalCostUSD(_ context.Context) (float64, error) {
	return s.dailySpent, nil
}

func TestRetryLLM_RetriesTemporaryAndSucceeds(t *testing.T) {
	stub := &stubLLM{
		fn: func(call int) (GenerateResponse, error) {
			if call < 3 {
				return GenerateResponse{}, &ProviderError{
					Provider:   "openai",
					StatusCode: 429,
					Message:    "rate limited",
					Temporary:  true,
				}
			}
			return GenerateResponse{Text: "ok", Provider: "openai"}, nil
		},
	}

	r := NewRetryLLM(stub, 3, time.Millisecond)
	resp, err := r.Generate(context.Background(), GenerateRequest{Step: "test"})
	if err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if resp.Text != "ok" || stub.calls != 3 {
		t.Fatalf("unexpected resp=%+v calls=%d", resp, stub.calls)
	}
}

func TestRetryLLM_DoesNotRetryPermanentError(t *testing.T) {
	stub := &stubLLM{
		fn: func(call int) (GenerateResponse, error) {
			return GenerateResponse{}, &ProviderError{
				Provider:   "openai",
				StatusCode: 400,
				Message:    "bad request",
				Temporary:  false,
			}
		},
	}

	r := NewRetryLLM(stub, 3, time.Millisecond)
	_, err := r.Generate(context.Background(), GenerateRequest{Step: "test"})
	if err == nil {
		t.Fatal("expected error")
	}
	if stub.calls != 1 {
		t.Fatalf("permanent error should not retry, got %d calls", stub.calls)
	}
}

func TestFallbackLLM_SwitchesToSecondProvider(t *testing.T) {
	p1 := &stubLLM{
		fn: func(int) (GenerateResponse, error) {
			return GenerateResponse{}, &ProviderError{
				Provider:   "ollama",
				StatusCode: 500,
				Message:    "server error",
				Temporary:  true,
			}
		},
	}
	p2 := &stubLLM{
		fn: func(int) (GenerateResponse, error) {
			return GenerateResponse{Text: "from fallback", Provider: "openai"}, nil
		},
	}

	fb := NewFallbackLLM(p1, p2)
	resp, err := fb.Generate(context.Background(), GenerateRequest{Step: "generate"})
	if err != nil {
		t.Fatalf("expected fallback success, got %v", err)
	}
	if resp.Text != "from fallback" || resp.Provider != "openai" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestBudgetLLM_BlocksWhenExceeded(t *testing.T) {
	stub := &stubLLM{
		fn: func(int) (GenerateResponse, error) {
			return GenerateResponse{Text: "should not run"}, nil
		},
	}

	b := NewBudgetLLM(stub, stubCostChecker{spent: 1.50}, 1.00, 10.00)
	ctx := WithCallMeta(context.Background(), 42, nil)
	_, err := b.Generate(ctx, GenerateRequest{Step: "generate"})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded, got %v", err)
	}
	if stub.calls != 0 {
		t.Fatalf("underlying llm should not be called when budget exceeded")
	}

	// Daily budget circuit breaker check.
	bDaily := NewBudgetLLM(stub, stubCostChecker{spent: 0.1, dailySpent: 12.0}, 5.00, 10.00)
	_, err = bDaily.Generate(ctx, GenerateRequest{Step: "generate"})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected daily ErrBudgetExceeded, got %v", err)
	}
}

func TestExtractJSON(t *testing.T) {
	raw := "Here is your JSON:\n```json\n{\"a\": 1, \"b\": \"ok\"}\n```\nDone."
	got := ExtractJSON(raw)
	if got != `{"a": 1, "b": "ok"}` {
		t.Fatalf("ExtractJSON = %q", got)
	}
}

func TestNormalizeVectorDim(t *testing.T) {
	v := NormalizeVectorDim([]float32{3, 4}, VectorDimensions)
	if len(v) != VectorDimensions {
		t.Fatalf("len = %d, want %d", len(v), VectorDimensions)
	}
	if v[0] < 0.59 || v[0] > 0.61 || v[1] < 0.79 || v[1] > 0.81 {
		t.Fatalf("unexpected normalized values: %v, %v", v[0], v[1])
	}
}
