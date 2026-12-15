package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPServer_InitializeToolsAndCall(t *testing.T) {
	apiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "secret-mcp-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/stats":
			_, _ = w.Write([]byte(`{"active_jobs":0,"daily_budget_usd":10}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":42,"status":"pending","estimated_cost_usd":0.06}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/articles/99":
			_, _ = w.Write([]byte(`{"id":99,"title":"Тест SEO","body":"# Тест SEO\n\nТекст"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/articles/99/context":
			_, _ = w.Write([]byte(`{"cluster":{"main_keyword":"3d модель по фото"},"qc_rules":{"max_meta_title_len":60}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/articles/99/draft":
			_, _ = w.Write([]byte(`{"article":{"id":99,"status":"checked"},"qc_report":{"passed":true},"job_status":"done"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiMock.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_seo_job","arguments":{"url":"https://example.com","articles_count":2,"provider":"mock"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_article","arguments":{"article_id":99}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"unblo://stats"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_article_writing_context","arguments":{"article_id":99}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"submit_article_draft","arguments":{"article_id":99,"title":"Тест","body":"# Тест\n\n## Раздел\n\nКонтент","author":"gemini-mcp"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := New(apiMock.URL, "secret-mcp-key")
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected 7 JSON-RPC responses (notification ignored), got %d:\n%s", len(lines), out.String())
	}

	// Verify initialize
	var r1 map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &r1); err != nil || r1["error"] != nil {
		t.Fatalf("initialize failed: %s", lines[0])
	}

	// Verify tools/list returned all 12 tools
	var r2 struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &r2); err != nil || len(r2.Result.Tools) != 12 {
		t.Fatalf("expected 12 tools, got %d (%s)", len(r2.Result.Tools), lines[1])
	}

	// Verify create_seo_job tool call succeeded
	var r3 struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &r3); err != nil || r3.Result.IsError || len(r3.Result.Content) == 0 || !strings.Contains(r3.Result.Content[0].Text, `"id": 42`) {
		t.Fatalf("unexpected create_seo_job result: %s", lines[2])
	}

	// Verify get_article tool call succeeded
	if !strings.Contains(lines[3], "Тест SEO") {
		t.Fatalf("unexpected get_article result: %s", lines[3])
	}

	// Verify resources/read unblo://stats
	if !strings.Contains(lines[4], "daily_budget_usd") {
		t.Fatalf("unexpected resources/read result: %s", lines[4])
	}

	// Verify get_article_writing_context and submit_article_draft
	if !strings.Contains(lines[5], "3d модель по фото") || strings.Contains(lines[5], `"isError":true`) {
		t.Fatalf("unexpected get_article_writing_context result: %s", lines[5])
	}
	if !strings.Contains(lines[6], "checked") || strings.Contains(lines[6], `"isError":true`) {
		t.Fatalf("unexpected submit_article_draft result: %s", lines[6])
	}
}

func TestMCPServer_ErrorsAndResourcesList(t *testing.T) {
	apiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer apiMock.Close()

	input := strings.Join([]string{
		`{not-valid-json`,
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"unknown/method"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"does_not_exist","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"list_jobs","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := New(apiMock.URL, "wrong-key")
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 responses, got %d:\n%s", len(lines), out.String())
	}

	if !strings.Contains(lines[0], "-32700") {
		t.Fatalf("expected parse error -32700, got %s", lines[0])
	}
	if !strings.Contains(lines[1], `"result":{}`) {
		t.Fatalf("expected empty ping result, got %s", lines[1])
	}
	if !strings.Contains(lines[2], "unblo://stats") || !strings.Contains(lines[2], "unblo://presets") || !strings.Contains(lines[2], "unblo://contexts") {
		t.Fatalf("expected 3 resources in resources/list, got %s", lines[2])
	}
	if !strings.Contains(lines[3], "-32601") {
		t.Fatalf("expected method not found -32601, got %s", lines[3])
	}
	if !strings.Contains(lines[4], `"isError":true`) {
		t.Fatalf("expected tool error for unknown tool, got %s", lines[4])
	}
	if !strings.Contains(lines[5], `"isError":true`) || !strings.Contains(lines[5], "401") {
		t.Fatalf("expected tool error with 401 status, got %s", lines[5])
	}
}
