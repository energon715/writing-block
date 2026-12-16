package publisher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"unblo-service/internal/config"
)

type ArticlePayload struct {
	ID              int64           `json:"id"`
	JobID           int64           `json:"job_id"`
	ClusterID       int64           `json:"cluster_id"`
	SiteURL         string          `json:"site_url"`
	Title           string          `json:"title"`
	MetaTitle       string          `json:"meta_title"`
	MetaDescription string          `json:"meta_description"`
	Body            string          `json:"body"`
	Brief           json.RawMessage `json:"brief,omitempty"`
	QCReport        json.RawMessage `json:"qc_report,omitempty"`
}

type Publisher interface {
	Enabled() bool
	Publish(ctx context.Context, article ArticlePayload) error
}

type WebhookPublisher struct {
	url        string
	token      string
	maxRetries int
	baseDelay  time.Duration
	client     *http.Client
}

func NewWebhookPublisher(cfg config.PublisherConfig) *WebhookPublisher {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	return &WebhookPublisher{
		url:        strings.TrimSpace(cfg.WebhookURL),
		token:      strings.TrimSpace(cfg.WebhookToken),
		maxRetries: maxRetries,
		baseDelay:  500 * time.Millisecond,
		client:     &http.Client{Timeout: timeout},
	}
}

func (p *WebhookPublisher) Enabled() bool {
	return p.url != ""
}

func (p *WebhookPublisher) Publish(ctx context.Context, article ArticlePayload) error {
	if !p.Enabled() {
		return nil
	}

	payloadBytes, err := json.Marshal(article)
	if err != nil {
		return fmt.Errorf("marshal article payload: %w", err)
	}

	idempotencyKey := fmt.Sprintf("writing-block-article-%d", article.ID)
	var lastErr error

	for attempt := 0; attempt <= p.maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(payloadBytes))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)
		if p.token != "" {
			req.Header.Set("Authorization", "Bearer "+p.token)
		}

		resp, err := p.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("webhook request failed: %w", err)
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("webhook returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
			if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				// Permanent 4xx error — do not retry.
				return lastErr
			}
		}

		if attempt < p.maxRetries {
			delay := p.baseDelay << attempt
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}

	return lastErr
}
