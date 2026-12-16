package keywords

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"unblo-service/internal/db"
	keywordsv1 "unblo-service/internal/gen/keywords/v1"
	"unblo-service/internal/grpckit"

	"github.com/jackc/pgx/v5"
)

type countingSource struct {
	calls atomic.Int32
	delay time.Duration
}

func (c *countingSource) Expand(ctx context.Context, seeds []string) ([]Keyword, error) {
	c.calls.Add(1)
	if c.delay > 0 {
		select {
		case <-time.After(c.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []Keyword{
		{Phrase: "seo аудит", Shows: 1200},
		{Phrase: "seo статьи", Shows: 640},
	}, nil
}

func TestKeywordsGRPC_SingleflightAndAuth(t *testing.T) {
	const token = "kw-secret"
	upstream := &countingSource{delay: 80 * time.Millisecond}

	srv, _ := grpckit.NewServer(ServiceName, token)
	keywordsv1.RegisterKeywordsServiceServer(srv, NewGRPCServer(upstream, "mock"))

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	client, err := NewGRPCClient(lis.Addr().String(), token, 5*time.Second, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// Fire 6 concurrent RPCs with the same seeds in different order & casing.
	const callers = 6
	var wg sync.WaitGroup
	errCh := make(chan error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			seeds := []string{"SEO аудит", "seo   статьи"}
			if idx%2 == 1 {
				seeds = []string{"seo статьи", "seo аудит", "SEO аудит"}
			}
			kws, err := client.Expand(context.Background(), seeds)
			if err != nil {
				errCh <- err
				return
			}
			if len(kws) != 2 {
				t.Errorf("expected 2 keywords, got %d", len(kws))
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("expand failed: %v", err)
	}

	if got := upstream.calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce %d calls into 1, got %d", callers, got)
	}

	// Wrong token rejected.
	badClient, err := NewGRPCClient(lis.Addr().String(), "bad", 5*time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer badClient.Close()
	if _, err := badClient.Expand(context.Background(), []string{"seo"}); err == nil {
		t.Fatal("expected auth failure for wrong token")
	}
}

func TestFileCache_Persistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wordstat_cache.json")
	fc, err := NewFileCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fc.GetWordstatCache(context.Background(), "missing"); err != pgx.ErrNoRows {
		t.Fatalf("expected pgx.ErrNoRows, got %v", err)
	}

	payload := []byte(`[{"phrase":"кофе","shows":500}]`)
	if err := fc.UpsertWordstatCache(context.Background(), db.UpsertWordstatCacheParams{
		Seed:     "кофе|r=213",
		Response: payload,
	}); err != nil {
		t.Fatal(err)
	}

	// Reload from disk to confirm atomic persistence.
	reloaded, err := NewFileCache(path)
	if err != nil {
		t.Fatal(err)
	}
	row, err := reloaded.GetWordstatCache(context.Background(), "кофе|r=213")
	if err != nil {
		t.Fatal(err)
	}
	if string(row.Response) != string(payload) || !row.CreatedAt.Valid {
		t.Fatalf("unexpected reloaded row: %+v", row)
	}

	// TTL pruning drops expired entries while keeping fresh ones.
	reloaded.mu.Lock()
	reloaded.entries["stale"] = fileCacheEntry{
		Response:  payload,
		CreatedAt: time.Now().UTC().Add(-2 * time.Hour),
	}
	reloaded.mu.Unlock()
	reloaded.SetTTL(time.Hour)
	if _, err := reloaded.GetWordstatCache(context.Background(), "stale"); err != pgx.ErrNoRows {
		t.Fatalf("expected stale entry to be pruned, got %v", err)
	}
	if _, err := reloaded.GetWordstatCache(context.Background(), "кофе|r=213"); err != nil {
		t.Fatalf("expected fresh entry to remain, got %v", err)
	}
}
