package keywords

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/db"
)

type Keyword struct {
	Phrase string `json:"phrase"`
	Shows  int    `json:"shows"`
}

type KeywordSource interface {
	Expand(ctx context.Context, seeds []string) ([]Keyword, error)
}

type CacheStore interface {
	GetWordstatCache(ctx context.Context, seed string) (db.WordstatCache, error)
	UpsertWordstatCache(ctx context.Context, arg db.UpsertWordstatCacheParams) error
}

// NewFromConfig creates either the real Yandex Wordstat API client or the fixture-backed mock source.
func NewFromConfig(cfg config.KeywordsConfig, cache CacheStore) (KeywordSource, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Source)) {
	case "wordstat":
		if strings.TrimSpace(cfg.WordstatToken) == "" {
			return nil, fmt.Errorf("KEYWORDS_SOURCE=wordstat requires WORDSTAT_TOKEN")
		}
		regions, err := parseRegions(cfg.WordstatRegions)
		if err != nil {
			return nil, err
		}
		ttl := time.Duration(cfg.CacheTTLHours) * time.Hour
		if ttl <= 0 {
			ttl = 7 * 24 * time.Hour
		}
		return NewWordstatSource(cfg.WordstatAPIURL, cfg.WordstatToken, cfg.WordstatFolderID, regions, cfg.WordstatTimeout, cache, ttl), nil
	case "mock", "":
		return NewMockSource(cfg.MockFixturesPath), nil
	default:
		return nil, fmt.Errorf("unknown keywords source: %q", cfg.Source)
	}
}

func parseRegions(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var id int
		if _, err := fmt.Sscanf(p, "%d", &id); err != nil {
			return nil, fmt.Errorf("invalid wordstat region id %q: %w", p, err)
		}
		out = append(out, id)
	}
	return out, nil
}

// FormatExactPhrase builds a Wordstat exact-form query: "!word1 !word2".
func FormatExactPhrase(phrase string) string {
	words := strings.Fields(strings.TrimSpace(phrase))
	if len(words) == 0 {
		return ""
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = "!" + strings.Trim(w, `"'!+`)
	}
	return `"` + strings.Join(quoted, " ") + `"`
}

func normalizePhrase(p string) string {
	return strings.ToLower(strings.Join(strings.Fields(p), " "))
}

func marshalKeywords(kws []Keyword) ([]byte, error) {
	return json.Marshal(kws)
}

func unmarshalKeywords(data []byte) ([]Keyword, error) {
	var kws []Keyword
	if err := json.Unmarshal(data, &kws); err != nil {
		return nil, err
	}
	return kws, nil
}
