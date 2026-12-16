package keywords

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"unblo-service/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type memCache struct {
	data map[string]db.WordstatCache
}

func (m *memCache) GetWordstatCache(_ context.Context, seed string) (db.WordstatCache, error) {
	if row, ok := m.data[seed]; ok {
		return row, nil
	}
	return db.WordstatCache{}, pgx.ErrNoRows
}

func (m *memCache) UpsertWordstatCache(_ context.Context, arg db.UpsertWordstatCacheParams) error {
	m.data[arg.Seed] = db.WordstatCache{
		Seed:      arg.Seed,
		Response:  arg.Response,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	return nil
}

func TestWordstatSource_APICallAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Api-Key AQVN-test-token" {
			t.Errorf("unexpected auth header: %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{
			"results": [
				{"phrase": "уход за имплантами", "count": "420"},
				{"phrase": "чистка имплантов", "count": 180}
			],
			"associations": [
				{"phrase": "ирригатор для имплантов", "count": "150"}
			]
		}`))
	}))
	defer srv.Close()

	cache := &memCache{data: make(map[string]db.WordstatCache)}
	src := NewWordstatSource(srv.URL, "AQVN-test-token", "b1gtestfolder", []int{213}, 5*time.Second, cache, time.Hour)

	kws, err := src.Expand(context.Background(), []string{"уход за имплантами"})
	if err != nil {
		t.Fatalf("Expand failed: %v", err)
	}
	if len(kws) != 3 {
		t.Fatalf("expected 3 keywords, got %d", len(kws))
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 API call, got %d", hits.Load())
	}

	// Second call must hit cache.
	kws2, err := src.Expand(context.Background(), []string{"уход за имплантами"})
	if err != nil || len(kws2) != 3 {
		t.Fatalf("cached Expand failed: err=%v len=%d", err, len(kws2))
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 API call), got %d", hits.Load())
	}

	// Different region must miss cache and query Wordstat separately.
	srcSpb := NewWordstatSource(srv.URL, "AQVN-test-token", "b1gtestfolder", []int{2}, 5*time.Second, cache, time.Hour)
	if _, err := srcSpb.Expand(context.Background(), []string{"уход за имплантами"}); err != nil {
		t.Fatalf("SPb Expand failed: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected cache miss for different region (2 API calls), got %d", hits.Load())
	}
}

func TestMockSource_FixturesAndSynthesis(t *testing.T) {
	src := NewMockSource("../../testdata/wordstat_mock.json")
	kws, err := src.Expand(context.Background(), []string{"имплантация зубов", "ремонт кофемашин"})
	if err != nil {
		t.Fatalf("MockSource.Expand error: %v", err)
	}
	if len(kws) < 10 {
		t.Fatalf("expected at least 10 combined keywords, got %d", len(kws))
	}
}

func TestFormatExactPhrase(t *testing.T) {
	got := FormatExactPhrase("  уход за имплантами ")
	want := `"!уход !за !имплантами"`
	if got != want {
		t.Fatalf("FormatExactPhrase = %q, want %q", got, want)
	}
}
