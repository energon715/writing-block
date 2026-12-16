//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func setupTestAPI(t *testing.T) (*chi.Mux, *pgxpool.Pool, *db.Queries) {
	t.Helper()
	_ = godotenv.Load("../../../.env", "../../.env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping httpapi stress test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(pool.Close)

	queries := db.New(pool)
	cfg := &config.Config{
		Security: config.SecurityConfig{
			MaxActiveJobs: 50,
		},
		LLM: config.LLMConfig{
			EstimatedCostPerArticle: 0.03,
			JobBudgetUSD:            2.0,
			DailyBudgetUSD:          10.0,
		},
	}

	r := chi.NewRouter()
	jobsH := NewJobsHandler(pool, queries, cfg)
	artsH := NewArticlesHandler(pool, queries)
	presetsH := NewPresetsHandler(pool, queries)
	contextsH := NewContextsHandler(queries)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/jobs", jobsH.ListJobs)
		r.Post("/jobs", jobsH.CreateJob)
		r.Get("/jobs/{id}", jobsH.GetJob)
		r.Post("/jobs/{id}/cancel", jobsH.CancelJob)
		r.Post("/jobs/{id}/retry", jobsH.RetryJob)
		r.Post("/jobs/{id}/approve", jobsH.ApproveJob)
		r.Get("/jobs/{id}/events", jobsH.ListEvents)
		r.Get("/articles/{id}", artsH.GetArticle)
		r.Get("/articles/{id}/versions", artsH.ListVersions)
		r.Post("/articles/{id}/restore/{version}", artsH.RestoreVersion)
		r.Get("/presets", presetsH.List)
		r.Post("/presets", presetsH.Create)
		r.Delete("/presets/{id}", presetsH.Delete)
		r.Get("/contexts", contextsH.List)
		r.Post("/contexts", contextsH.Create)
		r.Delete("/contexts/{id}", contextsH.Delete)
	})

	return r, pool, queries
}

func TestStress_ConcurrentIdempotencyAndSameSiteAntiSpam(t *testing.T) {
	router, pool, _ := setupTestAPI(t)

	// Cleanup any existing active job for example.com before starting
	_, _ = pool.Exec(context.Background(), "UPDATE jobs SET status = 'cancelled' WHERE site_id IN (SELECT id FROM sites WHERE host = 'example.com') AND status NOT IN ('done','failed','cancelled')")

	idemKey := fmt.Sprintf("stress-idem-%d", time.Now().UnixNano())
	body := `{"url":"https://example.com","articles_count":1,"llm_override":{"provider":"mock"}}`

	// 1. Fire 15 concurrent identical requests with the SAME Idempotency-Key!
	var wg sync.WaitGroup
	var acceptedIDs sync.Map
	var err500 atomic.Int32
	var ok202 atomic.Int32

	for i := 0; i < 15; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", idemKey)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code >= 500 {
				err500.Add(1)
				t.Errorf("concurrent idempotency caused 500: %s", rec.Body.String())
				return
			}
			if rec.Code == http.StatusAccepted {
				ok202.Add(1)
				var resp CreateJobResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err == nil {
					acceptedIDs.Store(resp.ID, true)
				}
			}
		}()
	}
	wg.Wait()

	var uniqueJobs []int64
	acceptedIDs.Range(func(k, _ any) bool {
		uniqueJobs = append(uniqueJobs, k.(int64))
		return true
	})

	defer func() {
		for _, id := range uniqueJobs {
			_, _ = pool.Exec(context.Background(), "DELETE FROM jobs WHERE id = $1", id)
		}
	}()

	if err500.Load() > 0 {
		t.Fatalf("got %d 5xx responses under concurrent Idempotency-Key race!", err500.Load())
	}
	if ok202.Load() != 15 {
		t.Fatalf("expected all 15 concurrent Idempotency-Key requests to receive 202 Accepted, got %d", ok202.Load())
	}
	if len(uniqueJobs) != 1 {
		t.Fatalf("expected strictly 1 unique job created for 15 concurrent Idempotency-Key requests, got %d (%v)", len(uniqueJobs), uniqueJobs)
	}

	// 2. Now fire 10 concurrent requests WITHOUT Idempotency-Key for the SAME site -> MUST all get 409 Conflict!
	var conflict409 atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code == http.StatusConflict {
				conflict409.Add(1)
			} else if rec.Code == http.StatusAccepted {
				var resp CreateJobResponse
				_ = json.Unmarshal(rec.Body.Bytes(), &resp)
				_, _ = pool.Exec(context.Background(), "DELETE FROM jobs WHERE id = $1", resp.ID)
				t.Errorf("duplicate concurrent job allowed for same active site! id=%d", resp.ID)
			}
		}()
	}
	wg.Wait()

	if conflict409.Load() != 10 {
		t.Fatalf("expected all 10 duplicate site requests to return 409 Conflict, got %d", conflict409.Load())
	}
}

func TestStress_AdversarialAndMalformedInputs(t *testing.T) {
	router, _, _ := setupTestAPI(t)

	badPayloads := []struct {
		name     string
		body     string
		wantCode int
	}{
		{"empty body", "", http.StatusBadRequest},
		{"broken json", "{not json", http.StatusBadRequest},
		{"unknown field", `{"url":"https://example.com","articles_count":1,"admin":true}`, http.StatusBadRequest},
		{"articles_count 0", `{"url":"https://example.com","articles_count":0}`, http.StatusBadRequest},
		{"articles_count 99", `{"url":"https://example.com","articles_count":99}`, http.StatusBadRequest},
		{"negative delay", `{"url":"https://example.com","articles_count":1,"delay_seconds":-5}`, http.StatusBadRequest},
		{"excessive delay", `{"url":"https://example.com","articles_count":1,"delay_seconds":600}`, http.StatusBadRequest},
		{"invalid provider", `{"url":"https://example.com","articles_count":1,"llm_override":{"provider":"evil"}}`, http.StatusBadRequest},
		{"ssrf localhost", `{"url":"http://localhost:5432","articles_count":1}`, http.StatusBadRequest},
		{"ssrf aws metadata", `{"url":"http://169.254.169.254/latest/meta-data/","articles_count":1}`, http.StatusBadRequest},
		{"ssrf ipv4-mapped ipv6", `{"url":"http://[::ffff:127.0.0.1]","articles_count":1}`, http.StatusBadRequest},
		{"javascript scheme", `{"url":"javascript:alert(1)","articles_count":1}`, http.StatusBadRequest},
		{"mailto scheme", `{"url":"mailto:evil@example.com","articles_count":1}`, http.StatusBadRequest},
		{"data scheme", `{"url":"data:text/html,<h1>hi</h1>","articles_count":1}`, http.StatusBadRequest},
		{"sql injection in url", `{"url":"https://example.com'; DROP TABLE jobs;--","articles_count":1}`, http.StatusBadRequest},
		{"missing preset", `{"url":"https://example.com","articles_count":1,"preset_id":99999999}`, http.StatusBadRequest},
		{"missing context", `{"url":"https://example.com","articles_count":1,"context_ids":[99999999]}`, http.StatusBadRequest},
		{"huge body > 1MB", `{"url":"https://example.com","articles_count":1,"requirements":"` + strings.Repeat("a", 1200000) + `"}`, http.StatusBadRequest},
	}

	for _, tc := range badPayloads {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code >= 500 {
				t.Fatalf("input %q caused 5xx (%d): %s", tc.name, rec.Code, rec.Body.String())
			}
			if rec.Code != tc.wantCode && rec.Code != http.StatusConflict {
				t.Errorf("input %q: got status %d, want %d (body: %s)", tc.name, rec.Code, tc.wantCode, rec.Body.String())
			}
		})
	}

	// Bad path params must return 400 or 404, never 500.
	badPaths := []string{
		"/api/v1/jobs/0",
		"/api/v1/jobs/-42",
		"/api/v1/jobs/abc",
		"/api/v1/jobs/99999999999999999999999999",
		"/api/v1/jobs/99999999/events",
		"/api/v1/articles/0",
		"/api/v1/articles/99999999/versions",
	}
	for _, p := range badPaths {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code >= 500 || (rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound) {
			t.Errorf("GET %s returned %d (%s)", p, rec.Code, rec.Body.String())
		}
	}
}
