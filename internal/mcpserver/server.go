package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	ServerName      = "unblo-mcp"
	ServerVersion   = "1.0.0"
	ProtocolVersion = "2024-11-05"
)

type Server struct {
	baseURL string
	apiKey  string
	client  *http.Client
	writeMu sync.Mutex
}

func New(baseURL, apiKey string) *Server {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "http://localhost:8080"
	}
	return &Server{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:  strings.TrimSpace(apiKey),
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ServeStdio reads newline-delimited JSON-RPC 2.0 messages from in and writes responses to out.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = s.send(out, rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		// JSON-RPC notifications have no "id" and must not receive a response.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := s.handleRequest(ctx, req)
		if err := s.send(out, resp); err != nil {
			return err
		}
	}

	return scanner.Err()
}

func (s *Server) send(out io.Writer, resp rpcResponse) error {
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = out.Write(b)
	return err
}

func (s *Server) handleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		proto := ProtocolVersion
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &p) == nil && p.ProtocolVersion != "" {
			proto = p.ProtocolVersion
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    ServerName,
					"version": ServerVersion,
				},
				"instructions": "Unblo (writing-block) automates SEO semantic core collection via Yandex Wordstat, clustering/dedup via pgvector, article generation via Ollama/OpenRouter/Codex, and quality control. Check list_presets_and_contexts before launching create_seo_job.",
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolDefinitions()},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}
		}
		text, isErr := s.callTool(ctx, params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		}

	case "resources/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{
						"uri":         "unblo://stats",
						"name":        "Unblo System Stats & Budgets",
						"description": "Active jobs, daily/total LLM spend, budgets, and configured providers.",
						"mimeType":    "application/json",
					},
					{
						"uri":         "unblo://presets",
						"name":        "Generation Presets",
						"description": "Reusable LLM and SEO generation templates.",
						"mimeType":    "application/json",
					},
					{
						"uri":         "unblo://contexts",
						"name":        "Brand & Domain Contexts",
						"description": "Saved brand voice, facts, pricing, and restrictions injected into prompts.",
						"mimeType":    "application/json",
					},
				},
			},
		}

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid resources/read params"},
			}
		}
		var path string
		switch params.URI {
		case "unblo://stats":
			path = "/api/v1/stats"
		case "unblo://presets":
			path = "/api/v1/presets"
		case "unblo://contexts":
			path = "/api/v1/contexts"
		default:
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "unknown resource uri: " + params.URI},
			}
		}
		body, err := s.doAPI(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32603, Message: err.Error()},
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{
					{
						"uri":      params.URI,
						"mimeType": "application/json",
						"text":     string(body),
					},
				},
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, bool) {
	if len(rawArgs) == 0 {
		rawArgs = []byte("{}")
	}

	switch name {
	case "list_presets_and_contexts":
		statsBody, err := s.doAPI(ctx, http.MethodGet, "/api/v1/stats", nil, nil)
		if err != nil {
			return "Failed to fetch stats: " + err.Error(), true
		}
		presetsBody, err := s.doAPI(ctx, http.MethodGet, "/api/v1/presets", nil, nil)
		if err != nil {
			return "Failed to fetch presets: " + err.Error(), true
		}
		contextsBody, err := s.doAPI(ctx, http.MethodGet, "/api/v1/contexts", nil, nil)
		if err != nil {
			return "Failed to fetch contexts: " + err.Error(), true
		}
		combined := map[string]json.RawMessage{
			"stats":    statsBody,
			"presets":  presetsBody,
			"contexts": contextsBody,
		}
		return prettyJSON(combined), false

	case "add_brand_context":
		var args struct {
			Name     string `json:"name"`
			Category string `json:"category"`
			Content  string `json:"content"`
			SiteID   *int64 `json:"site_id,omitempty"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "Invalid arguments: " + err.Error(), true
		}
		body, err := s.doAPI(ctx, http.MethodPost, "/api/v1/contexts", args, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "create_seo_job":
		var args struct {
			URL             string   `json:"url"`
			ArticlesCount   int      `json:"articles_count"`
			Requirements    *string  `json:"requirements,omitempty"`
			PresetID        *int64   `json:"preset_id,omitempty"`
			ContextIDs      []int64  `json:"context_ids,omitempty"`
			Provider        string   `json:"provider,omitempty"`
			Model           string   `json:"model,omitempty"`
			RequireApproval bool     `json:"require_approval,omitempty"`
			CustomSeeds     []string `json:"custom_seeds,omitempty"`
			IdempotencyKey  string   `json:"idempotency_key,omitempty"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "Invalid arguments: " + err.Error(), true
		}
		if args.ArticlesCount <= 0 {
			args.ArticlesCount = 3
		}
		payload := map[string]any{
			"url":              args.URL,
			"articles_count":   args.ArticlesCount,
			"require_approval": args.RequireApproval,
		}
		if args.Requirements != nil && strings.TrimSpace(*args.Requirements) != "" {
			payload["requirements"] = *args.Requirements
		}
		if args.PresetID != nil && *args.PresetID > 0 {
			payload["preset_id"] = *args.PresetID
		}
		if len(args.ContextIDs) > 0 {
			payload["context_ids"] = args.ContextIDs
		}
		if len(args.CustomSeeds) > 0 {
			payload["custom_seeds"] = args.CustomSeeds
		}
		if args.Provider != "" || args.Model != "" {
			ov := map[string]any{}
			if args.Provider != "" {
				ov["provider"] = args.Provider
			}
			if args.Model != "" {
				ov["model"] = args.Model
			}
			payload["llm_override"] = ov
		}
		headers := map[string]string{}
		if args.IdempotencyKey != "" {
			headers["Idempotency-Key"] = args.IdempotencyKey
		}
		body, err := s.doAPI(ctx, http.MethodPost, "/api/v1/jobs", payload, headers)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "list_jobs":
		var args struct {
			Status   string `json:"status"`
			Archived string `json:"archived"`
			Query    string `json:"q"`
			Limit    int    `json:"limit"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		qs := url.Values{}
		if args.Status != "" {
			qs.Set("status", args.Status)
		}
		if args.Archived != "" {
			qs.Set("archived", args.Archived)
		}
		if args.Query != "" {
			qs.Set("q", args.Query)
		}
		if args.Limit > 0 {
			qs.Set("limit", fmt.Sprintf("%d", args.Limit))
		}
		path := "/api/v1/jobs"
		if encoded := qs.Encode(); encoded != "" {
			path += "?" + encoded
		}
		body, err := s.doAPI(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "get_job_status":
		var args struct {
			JobID int64 `json:"job_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.JobID <= 0 {
			return "job_id (> 0) is required", true
		}
		jobBody, err := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", args.JobID), nil, nil)
		if err != nil {
			return err.Error(), true
		}
		artsBody, _ := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d/articles", args.JobID), nil, nil)
		eventsBody, _ := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d/events", args.JobID), nil, nil)

		out := map[string]json.RawMessage{
			"job":      jobBody,
			"articles": artsBody,
			"events":   eventsBody,
		}
		return prettyJSON(out), false

	case "manage_job":
		var args struct {
			JobID      int64   `json:"job_id"`
			Action     string  `json:"action"` // cancel | retry | approve | archive | unarchive
			ArticleIDs []int64 `json:"article_ids,omitempty"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.JobID <= 0 {
			return "job_id and action are required", true
		}
		var path string
		var payload any
		switch strings.ToLower(strings.TrimSpace(args.Action)) {
		case "cancel":
			path = fmt.Sprintf("/api/v1/jobs/%d/cancel", args.JobID)
		case "retry":
			path = fmt.Sprintf("/api/v1/jobs/%d/retry", args.JobID)
		case "approve":
			path = fmt.Sprintf("/api/v1/jobs/%d/approve", args.JobID)
			payload = map[string]any{"article_ids": args.ArticleIDs}
		case "archive":
			path = fmt.Sprintf("/api/v1/jobs/%d/archive", args.JobID)
		case "unarchive":
			path = fmt.Sprintf("/api/v1/jobs/%d/unarchive", args.JobID)
		default:
			return "action must be one of: cancel, retry, approve, archive, unarchive", true
		}
		body, err := s.doAPI(ctx, http.MethodPost, path, payload, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "get_job_keywords":
		var args struct {
			JobID int64 `json:"job_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.JobID <= 0 {
			return "job_id (> 0) is required", true
		}
		body, err := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d/keywords", args.JobID), nil, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "search_articles":
		var args struct {
			Query    string `json:"q"`
			Status   string `json:"status"`
			Archived string `json:"archived"`
			Limit    int    `json:"limit"`
			Offset   int    `json:"offset"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		qs := url.Values{}
		if args.Query != "" {
			qs.Set("q", args.Query)
		}
		if args.Status != "" {
			qs.Set("status", args.Status)
		}
		if args.Archived != "" {
			qs.Set("archived", args.Archived)
		}
		if args.Limit > 0 {
			qs.Set("limit", fmt.Sprintf("%d", args.Limit))
		}
		if args.Offset > 0 {
			qs.Set("offset", fmt.Sprintf("%d", args.Offset))
		}
		path := "/api/v1/articles"
		if encoded := qs.Encode(); encoded != "" {
			path += "?" + encoded
		}
		body, err := s.doAPI(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "get_article":
		var args struct {
			ArticleID int64 `json:"article_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ArticleID <= 0 {
			return "article_id (> 0) is required", true
		}
		body, err := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/articles/%d", args.ArticleID), nil, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "regenerate_article":
		var args struct {
			ArticleID int64  `json:"article_id"`
			Feedback  string `json:"feedback"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ArticleID <= 0 {
			return "article_id (> 0) is required", true
		}
		body, err := s.doAPI(ctx, http.MethodPost, fmt.Sprintf("/api/v1/articles/%d/regenerate", args.ArticleID), map[string]string{
			"feedback": args.Feedback,
		}, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "get_article_writing_context":
		var args struct {
			ArticleID int64 `json:"article_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ArticleID <= 0 {
			return "article_id (> 0) is required", true
		}
		body, err := s.doAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/articles/%d/context", args.ArticleID), nil, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	case "submit_article_draft":
		var args struct {
			ArticleID          int64           `json:"article_id"`
			Title              string          `json:"title"`
			MetaTitle          string          `json:"meta_title"`
			MetaDescription    string          `json:"meta_description"`
			Body               string          `json:"body"`
			Brief              json.RawMessage `json:"brief,omitempty"`
			Author             string          `json:"author,omitempty"`
			SelfScore          *float64        `json:"self_score,omitempty"`
			SelfSummary        string          `json:"self_summary,omitempty"`
			CompleteJobIfReady *bool           `json:"complete_job_if_ready,omitempty"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ArticleID <= 0 {
			return "article_id (> 0), title, and body are required", true
		}
		if strings.TrimSpace(args.Title) == "" || strings.TrimSpace(args.Body) == "" {
			return "title and body must be non-empty", true
		}
		payload := map[string]any{
			"title":            args.Title,
			"meta_title":       args.MetaTitle,
			"meta_description": args.MetaDescription,
			"body":             args.Body,
		}
		if len(args.Brief) > 0 {
			payload["brief"] = args.Brief
		}
		if strings.TrimSpace(args.Author) != "" {
			payload["author"] = args.Author
		}
		if args.SelfScore != nil {
			payload["self_score"] = *args.SelfScore
		}
		if strings.TrimSpace(args.SelfSummary) != "" {
			payload["self_summary"] = args.SelfSummary
		}
		if args.CompleteJobIfReady != nil {
			payload["complete_job_if_ready"] = *args.CompleteJobIfReady
		}
		body, err := s.doAPI(ctx, http.MethodPut, fmt.Sprintf("/api/v1/articles/%d/draft", args.ArticleID), payload, nil)
		if err != nil {
			return err.Error(), true
		}
		return prettyRaw(body), false

	default:
		return "unknown tool: " + name, true
	}
}

func (s *Server) doAPI(ctx context.Context, method, path string, payload any, extraHeaders map[string]string) ([]byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.apiKey != "" {
		req.Header.Set("X-API-Key", s.apiKey)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Unblo API at %s (is cmd/api running?): %w", s.baseURL, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API %s %s failed (HTTP %d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	return respBytes, nil
}

func prettyJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}

func prettyRaw(raw []byte) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw)
	}
	return buf.String()
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_presets_and_contexts",
			"description": "Inspect available LLM providers, daily/job budgets, generation presets, and saved brand contexts before creating a job.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "add_brand_context",
			"description": "Save reusable brand voice, product facts, pricing, or legal restrictions into Unblo so generated SEO articles and the QC judge rely on them.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"name", "category", "content"},
				"properties": map[string]any{
					"name":     map[string]any{"type": "string", "description": "Short descriptive title"},
					"category": map[string]any{"type": "string", "enum": []string{"brand_voice", "facts", "products", "restrictions", "custom"}},
					"content":  map[string]any{"type": "string", "description": "Context text (facts, tone guidelines, disclaimers)"},
					"site_id":  map[string]any{"type": "integer", "description": "Optional site ID scope (omit for global context)"},
				},
			},
		},
		{
			"name":        "create_seo_job",
			"description": "Start an async SEO article generation job (crawl -> Wordstat semantic core -> pgvector dedup -> brief -> article -> QC). Set require_approval=true to pause after topic clustering for review.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"url", "articles_count"},
				"properties": map[string]any{
					"url":              map[string]any{"type": "string", "description": "Target website URL (e.g. https://example.com)"},
					"articles_count":   map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "description": "Number of SEO articles to generate"},
					"requirements":     map[string]any{"type": "string", "description": "Extra editorial requirements"},
					"preset_id":        map[string]any{"type": "integer", "description": "Optional generation preset ID"},
					"context_ids":      map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Optional brand context IDs to inject"},
					"provider":         map[string]any{"type": "string", "enum": []string{"ollama", "openai", "codex_cli", "mock"}, "description": "Optional LLM provider override"},
					"model":            map[string]any{"type": "string", "description": "Optional explicit LLM model override"},
					"require_approval": map[string]any{"type": "boolean", "description": "Pause after planning (awaiting_approval) before generating text"},
					"custom_seeds":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional seed phrases (skips crawling when provided)"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Optional key to prevent duplicate job creation"},
				},
			},
		},
		{
			"name":        "list_jobs",
			"description": "List active or archived SEO generation jobs with optional search and status filter.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":   map[string]any{"type": "string"},
					"archived": map[string]any{"type": "string", "enum": []string{"active", "archived", "all"}, "default": "active"},
					"q":        map[string]any{"type": "string", "description": "Search by host or requirements"},
					"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
		},
		{
			"name":        "get_job_status",
			"description": "Get detailed status, total cost, planned/generated articles, and recent audit events for a job.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"job_id"},
				"properties": map[string]any{"job_id": map[string]any{"type": "integer"}},
			},
		},
		{
			"name":        "manage_job",
			"description": "Control an existing job: cancel, retry from checkpoint, approve planned topics (optionally selecting article_ids), archive, or unarchive.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"job_id", "action"},
				"properties": map[string]any{
					"job_id":      map[string]any{"type": "integer"},
					"action":      map[string]any{"type": "string", "enum": []string{"cancel", "retry", "approve", "archive", "unarchive"}},
					"article_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Optional subset of article IDs when action=approve"},
				},
			},
		},
		{
			"name":        "get_job_keywords",
			"description": "Retrieve Yandex Wordstat keywords, monthly shows, frequency groups (high/mid/low), scores, and clusters for a job.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"job_id"},
				"properties": map[string]any{"job_id": map[string]any{"type": "integer"}},
			},
		},
		{
			"name":        "search_articles",
			"description": "Search the global journal of all generated articles across all sites and jobs.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"q":        map[string]any{"type": "string", "description": "Search query across title, meta title, domain, and cluster"},
					"status":   map[string]any{"type": "string", "enum": []string{"pending", "brief_ready", "generated", "checked", "published", "failed", "cancelled"}},
					"archived": map[string]any{"type": "string", "enum": []string{"all", "active", "archived"}},
					"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
					"offset":   map[string]any{"type": "integer", "minimum": 0},
				},
			},
		},
		{
			"name":        "get_article",
			"description": "Fetch the complete SEO article by ID including Markdown body, meta_title, meta_description, JSON brief, and QC report.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"article_id"},
				"properties": map[string]any{"article_id": map[string]any{"type": "integer"}},
			},
		},
		{
			"name":        "regenerate_article",
			"description": "Queue manual regeneration of a single article with optional editorial feedback (the previous version is preserved as a snapshot).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"article_id"},
				"properties": map[string]any{
					"article_id": map[string]any{"type": "integer"},
					"feedback":   map[string]any{"type": "string", "description": "Editorial instructions for regeneration"},
				},
			},
		},
		{
			"name":        "get_article_writing_context",
			"description": "Fetch full authoring context for an article (crawled site pages/facts, Wordstat cluster keywords, brand contexts, editorial requirements, and SEO QC thresholds) so the connected AI agent (Gemini/Claude/Cursor) can write or edit the article directly.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"article_id"},
				"properties": map[string]any{"article_id": map[string]any{"type": "integer"}},
			},
		},
		{
			"name":        "submit_article_draft",
			"description": "Save an SEO article written directly by the connected AI agent (Gemini/Claude/Cursor) into Unblo. Automatically snapshots the previous version, runs goldmark programmatic SEO QC (H1/H2, meta lengths, word count, keyword density), stores pgvector dedup embedding, and optionally marks the job done.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"article_id", "title", "body"},
				"properties": map[string]any{
					"article_id":            map[string]any{"type": "integer", "description": "Target article ID from get_job_status"},
					"title":                 map[string]any{"type": "string", "description": "Main H1 article title"},
					"meta_title":            map[string]any{"type": "string", "description": "SEO meta title (<= 60 chars)"},
					"meta_description":      map[string]any{"type": "string", "description": "SEO meta description (<= 160 chars)"},
					"body":                  map[string]any{"type": "string", "description": "Full Markdown article starting with a single # H1 and ## H2 sections"},
					"brief":                 map[string]any{"type": "object", "description": "Optional SEO brief JSON (main_keyword, secondary_keywords, intent, h2_sections, tone, min_words, max_words)"},
					"author":                map[string]any{"type": "string", "description": "Author identifier (e.g. gemini-mcp, claude-mcp)"},
					"self_score":            map[string]any{"type": "number", "minimum": 0, "maximum": 10, "description": "Optional self-review QC score (0..10)"},
					"self_summary":          map[string]any{"type": "string", "description": "Optional self-review QC summary"},
					"complete_job_if_ready": map[string]any{"type": "boolean", "description": "Mark parent job as done if all articles are checked/published (default true)"},
				},
			},
		},
	}
}
