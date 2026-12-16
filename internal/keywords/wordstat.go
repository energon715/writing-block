package keywords

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"writing-block/internal/db"

	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"
)

// WordstatSource integrates with Yandex Cloud Search API v2 (/v2/wordstat/topRequests)
// as well as legacy OAuth Wordstat endpoints, with Postgres-backed caching and rate limiting.
type WordstatSource struct {
	apiURL   string
	token    string
	folderID string
	regions  []int
	client   *http.Client
	cache    CacheStore
	cacheTTL time.Duration
	limiter  *rate.Limiter
}

func NewWordstatSource(
	apiURL, token, folderID string,
	regions []int,
	timeout time.Duration,
	cache CacheStore,
	cacheTTL time.Duration,
) *WordstatSource {
	if apiURL == "" {
		apiURL = "https://searchapi.api.cloud.yandex.net/v2/wordstat/topRequests"
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &WordstatSource{
		apiURL:   apiURL,
		token:    token,
		folderID: strings.TrimSpace(folderID),
		regions:  regions,
		client:   &http.Client{Timeout: timeout},
		cache:    cache,
		cacheTTL: cacheTTL,
		limiter:  rate.NewLimiter(rate.Limit(3), 1),
	}
}

// flexInt parses both JSON numbers (420) and ProtoJSON int64 strings ("420").
type flexInt int

func (f *flexInt) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	s = strings.Trim(s, `"`)
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*f = flexInt(v)
	return nil
}

type wordstatCloudRequest struct {
	Phrase     string   `json:"phrase"`
	NumPhrases int      `json:"numPhrases,omitempty"`
	Regions    []string `json:"regions,omitempty"`
	Devices    []string `json:"devices,omitempty"`
	FolderID   string   `json:"folderId,omitempty"`
}

type wordstatLegacyRequest struct {
	Phrase  string   `json:"phrase"`
	Regions []int    `json:"regions,omitempty"`
	Devices []string `json:"devices,omitempty"`
}

type wordstatItem struct {
	Phrase string  `json:"phrase"`
	Count  flexInt `json:"count"`
}

type wordstatResponse struct {
	// Yandex Cloud Search API v2 uses "results" + "associations".
	Results []wordstatItem `json:"results"`
	// Legacy Wordstat API uses "topRequests" + "associations".
	TopRequests  []wordstatItem `json:"topRequests"`
	Associations []wordstatItem `json:"associations"`
	Error        string         `json:"error,omitempty"`
	Message      string         `json:"message,omitempty"`
}

func (w *WordstatSource) isCloudAPI() bool {
	return strings.Contains(w.apiURL, "cloud.yandex.net") || strings.HasPrefix(w.token, "AQVN")
}

func (w *WordstatSource) Expand(ctx context.Context, seeds []string) ([]Keyword, error) {
	merged := make(map[string]int)

	for _, rawSeed := range seeds {
		seed := normalizePhrase(rawSeed)
		if seed == "" {
			continue
		}

		kws, err := w.expandSeed(ctx, seed)
		if err != nil {
			slog.Warn("wordstat expand seed failed", "seed", seed, "error", err)
			continue
		}
		for _, kw := range kws {
			p := normalizePhrase(kw.Phrase)
			if p == "" || kw.Shows <= 0 {
				continue
			}
			if prev, ok := merged[p]; !ok || kw.Shows > prev {
				merged[p] = kw.Shows
			}
		}
	}

	if len(merged) == 0 && len(seeds) > 0 {
		return nil, fmt.Errorf("wordstat returned no keywords for %d seeds", len(seeds))
	}

	out := make([]Keyword, 0, len(merged))
	for phrase, shows := range merged {
		out = append(out, Keyword{Phrase: phrase, Shows: shows})
	}
	slices.SortFunc(out, func(a, b Keyword) int {
		if a.Shows != b.Shows {
			return b.Shows - a.Shows
		}
		return strings.Compare(a.Phrase, b.Phrase)
	})
	return out, nil
}

func (w *WordstatSource) cacheKey(seed string) string {
	norm := strings.ToLower(strings.TrimSpace(seed))
	if len(w.regions) == 0 {
		return norm
	}
	regs := append([]int(nil), w.regions...)
	slices.Sort(regs)
	parts := make([]string, len(regs))
	for i, r := range regs {
		parts[i] = strconv.Itoa(r)
	}
	return norm + "|r=" + strings.Join(parts, ",")
}

func (w *WordstatSource) expandSeed(ctx context.Context, seed string) ([]Keyword, error) {
	key := w.cacheKey(seed)
	// 1. Check Postgres cache (scoped by normalized seed and sorted regions).
	if w.cache != nil {
		row, err := w.cache.GetWordstatCache(ctx, key)
		if err == nil && row.CreatedAt.Valid && time.Since(row.CreatedAt.Time) < w.cacheTTL {
			if cached, err := unmarshalKeywords(row.Response); err == nil {
				return cached, nil
			}
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.Debug("wordstat cache lookup error", "seed", seed, "error", err)
		}
	}

	// 2. Call Yandex Wordstat API.
	if err := w.limiter.Wait(ctx); err != nil {
		return nil, err
	}

	var bodyBytes []byte
	var err error
	authHeader := "Bearer " + w.token

	if w.isCloudAPI() {
		strRegions := make([]string, len(w.regions))
		for i, r := range w.regions {
			strRegions[i] = strconv.Itoa(r)
		}
		reqBody := wordstatCloudRequest{
			Phrase:     seed,
			NumPhrases: 50,
			Regions:    strRegions,
			Devices:    []string{"DEVICE_ALL"},
			FolderID:   w.folderID,
		}
		bodyBytes, err = json.Marshal(reqBody)
		if strings.HasPrefix(w.token, "AQVN") {
			authHeader = "Api-Key " + w.token
		}
	} else {
		reqBody := wordstatLegacyRequest{
			Phrase:  seed,
			Regions: w.regions,
			Devices: []string{"all"},
		}
		bodyBytes, err = json.Marshal(reqBody)
	}
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, w.apiURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json;charset=utf-8")
	httpReq.Header.Set("Authorization", authHeader)

	resp, err := w.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("wordstat http error: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("wordstat status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed wordstatResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("wordstat decode error: %w", err)
	}
	if parsed.Error != "" {
		return nil, fmt.Errorf("wordstat api error: %s", parsed.Error)
	}
	if parsed.Message != "" && len(parsed.Results) == 0 && len(parsed.TopRequests) == 0 {
		return nil, fmt.Errorf("wordstat api error: %s", parsed.Message)
	}

	kws := make([]Keyword, 0, len(parsed.Results)+len(parsed.TopRequests)+len(parsed.Associations))
	for _, item := range parsed.Results {
		kws = append(kws, Keyword{Phrase: item.Phrase, Shows: int(item.Count)})
	}
	for _, item := range parsed.TopRequests {
		kws = append(kws, Keyword{Phrase: item.Phrase, Shows: int(item.Count)})
	}
	for _, item := range parsed.Associations {
		kws = append(kws, Keyword{Phrase: item.Phrase, Shows: int(item.Count)})
	}

	// 3. Persist to cache.
	if w.cache != nil {
		if encoded, err := marshalKeywords(kws); err == nil {
			_ = w.cache.UpsertWordstatCache(ctx, db.UpsertWordstatCacheParams{
				Seed:     key,
				Response: encoded,
			})
		}
	}

	return kws, nil
}
