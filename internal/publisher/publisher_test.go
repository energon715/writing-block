package publisher

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"writing-block/internal/config"
)

func TestWebhookPublisher_Retries500AndSendsIdempotencyKey(t *testing.T) {
	var attempts atomic.Int32
	var gotKey string
	var gotPayload ArticlePayload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		gotKey = r.Header.Get("Idempotency-Key")
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected auth header: %q", r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)

		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	pub := NewWebhookPublisher(config.PublisherConfig{
		WebhookURL:   srv.URL,
		WebhookToken: "secret",
		Timeout:      5 * time.Second,
		MaxRetries:   2,
	})
	pub.baseDelay = time.Millisecond

	err := pub.Publish(context.Background(), ArticlePayload{
		ID:        77,
		JobID:     10,
		Title:     "Тестовая статья",
		MetaTitle: "SEO title",
		Body:      "# Тестовая статья\n\nТекст",
	})
	if err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts.Load())
	}
	if gotKey != "writing-block-article-77" {
		t.Fatalf("unexpected Idempotency-Key: %q", gotKey)
	}
	if gotPayload.Title != "Тестовая статья" {
		t.Fatalf("unexpected payload title: %q", gotPayload.Title)
	}
}
