package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func indexResponses(t *testing.T, raw string) (map[string]string, []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	byID := make(map[string]string, len(lines))
	var parseErrs []string
	for _, l := range lines {
		var env struct {
			ID json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal([]byte(l), &env); err != nil {
			t.Fatalf("invalid JSON-RPC line %q: %v", l, err)
		}
		key := strings.TrimSpace(string(env.ID))
		if key == "" || key == "null" {
			parseErrs = append(parseErrs, l)
			continue
		}
		byID[key] = l
	}
	return byID, parseErrs
}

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
			_, _ = w.Write([]byte(`{"id":42,"status":"pending","estimated_cost_usd":0}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/jobs/42":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/contexts/7":
			_, _ = w.Write([]byte(`{"id":7,"name":"Updated","category":"facts","content":"New"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/contexts/7":
			w.WriteHeader(http.StatusNoContent)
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
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"9999-01-01"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_seo_job","arguments":{"url":"https://example.com","articles_count":2,"provider":"mock"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_article","arguments":{"article_id":99}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"unblo://stats"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_article_writing_context","arguments":{"article_id":99}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"submit_article_draft","arguments":{"article_id":99,"title":"Тест","body":"# Тест\n\n## Раздел\n\nКонтент","author":"gemini-mcp"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"update_brand_context","arguments":{"context_id":7,"name":"Updated","category":"facts","content":"New"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"delete_brand_context","arguments":{"context_id":7}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"delete_job","arguments":{"job_id":42}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := New(apiMock.URL, "secret-mcp-key")
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	byID, _ := indexResponses(t, out.String())
	if len(byID) != 10 {
		t.Fatalf("expected 10 JSON-RPC responses, got %d:\n%s", len(byID), out.String())
	}

	// Unsupported protocolVersion falls back to default ProtocolVersion.
	if !strings.Contains(byID["1"], `"protocolVersion":"`+ProtocolVersion+`"`) {
		t.Fatalf("expected negotiated protocolVersion %s, got %s", ProtocolVersion, byID["1"])
	}

	// tools/list returns all 15 tools.
	var r2 struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(byID["2"]), &r2); err != nil || len(r2.Result.Tools) != 15 {
		t.Fatalf("expected 15 tools, got %d (%s)", len(r2.Result.Tools), byID["2"])
	}

	// Verify create_seo_job
	var r3 struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(byID["3"]), &r3); err != nil || r3.Result.IsError || !strings.Contains(r3.Result.Content[0].Text, `"id": 42`) {
		t.Fatalf("unexpected create_seo_job result: %s", byID["3"])
	}

	if !strings.Contains(byID["4"], "Тест SEO") {
		t.Fatalf("unexpected get_article result: %s", byID["4"])
	}
	if !strings.Contains(byID["5"], "daily_budget_usd") {
		t.Fatalf("unexpected resources/read result: %s", byID["5"])
	}
	if !strings.Contains(byID["6"], "3d модель по фото") || strings.Contains(byID["6"], `"isError":true`) {
		t.Fatalf("unexpected get_article_writing_context result: %s", byID["6"])
	}
	if !strings.Contains(byID["7"], "checked") || strings.Contains(byID["7"], `"isError":true`) {
		t.Fatalf("unexpected submit_article_draft result: %s", byID["7"])
	}
	if !strings.Contains(byID["8"], "Updated") || strings.Contains(byID["8"], `"isError":true`) {
		t.Fatalf("unexpected update_brand_context result: %s", byID["8"])
	}
	if !strings.Contains(byID["9"], "deleted") || strings.Contains(byID["9"], `"isError":true`) {
		t.Fatalf("unexpected delete_brand_context result: %s", byID["9"])
	}
	if !strings.Contains(byID["10"], "deleted") || strings.Contains(byID["10"], `"isError":true`) {
		t.Fatalf("unexpected delete_job result: %s", byID["10"])
	}
}

func TestMCPServer_ErrorsValidationAndPartialFailure(t *testing.T) {
	apiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/jobs/1":
			_, _ = w.Write([]byte(`{"id":1,"status":"done"}`))
		case "/api/v1/jobs/1/articles":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
		case "/api/v1/jobs/1/events":
			_, _ = w.Write([]byte(`{"events":[]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
		}
	}))
	defer apiMock.Close()

	input := strings.Join([]string{
		`{not-valid-json`,
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"unknown/method"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"does_not_exist","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"list_jobs","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"list_jobs","arguments":"bad-string"}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"create_seo_job","arguments":{"url":"https://example.com","articles_count":-5}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"submit_article_draft","arguments":{"article_id":1,"title":"T","body":"B","brief":"not-an-object"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"get_job_status","arguments":{"job_id":1}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := New(apiMock.URL, "wrong-key")
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	byID, parseErrs := indexResponses(t, out.String())
	if len(parseErrs) != 1 || !strings.Contains(parseErrs[0], "-32700") || !strings.Contains(parseErrs[0], `"id":null`) {
		t.Fatalf("expected parse error with id:null and -32700, got %v", parseErrs)
	}
	if !strings.Contains(byID["1"], `"result":{}`) {
		t.Fatalf("expected empty ping result, got %s", byID["1"])
	}
	if !strings.Contains(byID["2"], "unblo://stats") || !strings.Contains(byID["2"], "unblo://presets") || !strings.Contains(byID["2"], "unblo://contexts") {
		t.Fatalf("expected 3 resources, got %s", byID["2"])
	}
	if !strings.Contains(byID["3"], "-32601") {
		t.Fatalf("expected -32601, got %s", byID["3"])
	}
	if !strings.Contains(byID["4"], `"isError":true`) {
		t.Fatalf("expected tool error for unknown tool, got %s", byID["4"])
	}
	if !strings.Contains(byID["5"], `"isError":true`) || !strings.Contains(byID["5"], "401") {
		t.Fatalf("expected 401 tool error, got %s", byID["5"])
	}
	if !strings.Contains(byID["6"], `"isError":true`) {
		t.Fatalf("expected validation error for string arguments in list_jobs, got %s", byID["6"])
	}
	if !strings.Contains(byID["7"], `"isError":true`) || !strings.Contains(byID["7"], "between 1 and 20") {
		t.Fatalf("expected validation error for articles_count=-5, got %s", byID["7"])
	}
	if !strings.Contains(byID["8"], `"isError":true`) || !strings.Contains(byID["8"], "JSON object") {
		t.Fatalf("expected validation error for string brief, got %s", byID["8"])
	}
	if !strings.Contains(byID["9"], `"isError":true`) || !strings.Contains(byID["9"], "articles_error") {
		t.Fatalf("expected partial failure error surfaced in get_job_status, got %s", byID["9"])
	}
}

func TestMCPServer_ConcurrentNoHeadOfLineBlocking(t *testing.T) {
	apiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"jobs":[]}`))
	}))
	defer apiMock.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_jobs","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := New(apiMock.URL, "")
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(lines))
	}
	if !strings.Contains(lines[0], `"id":2`) {
		t.Fatalf("expected fast ping (id=2) to return before slow list_jobs (id=1), got order:\n%s", out.String())
	}
}
