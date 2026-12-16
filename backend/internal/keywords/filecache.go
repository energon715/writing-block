package keywords

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"unblo-service/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type fileCacheEntry struct {
	Response  json.RawMessage `json:"response"`
	CreatedAt time.Time       `json:"created_at"`
}

// FileCache is a lightweight, concurrency-safe CacheStore persisted to a JSON
// file via atomic temp-file rename. It allows the standalone keywords-svc to
// own its own cache state without connecting to the core Postgres database.
type FileCache struct {
	path    string
	ttl     time.Duration
	mu      sync.RWMutex
	entries map[string]fileCacheEntry
}

// SetTTL configures automatic pruning of expired entries during writes so the
// cache file cannot grow unbounded in long-running production deployments.
func (fc *FileCache) SetTTL(ttl time.Duration) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.ttl = ttl
	fc.pruneLocked(time.Now().UTC())
}

func (fc *FileCache) pruneLocked(now time.Time) {
	if fc.ttl <= 0 {
		return
	}
	for k, v := range fc.entries {
		if now.Sub(v.CreatedAt) > fc.ttl {
			delete(fc.entries, k)
		}
	}
}

// NewFileCache loads an existing cache file if present (or runs purely in memory
// when path is empty).
func NewFileCache(path string) (*FileCache, error) {
	fc := &FileCache{
		path:    path,
		entries: make(map[string]fileCacheEntry),
	}
	if path == "" {
		return fc, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fc, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &fc.entries)
	}
	return fc, nil
}

func (fc *FileCache) GetWordstatCache(_ context.Context, seed string) (db.WordstatCache, error) {
	fc.mu.RLock()
	entry, ok := fc.entries[seed]
	fc.mu.RUnlock()
	if !ok {
		return db.WordstatCache{}, pgx.ErrNoRows
	}
	return db.WordstatCache{
		Seed:      seed,
		Response:  append([]byte(nil), entry.Response...),
		CreatedAt: pgtype.Timestamptz{Time: entry.CreatedAt, Valid: true},
	}, nil
}

func (fc *FileCache) UpsertWordstatCache(_ context.Context, arg db.UpsertWordstatCacheParams) error {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	now := time.Now().UTC()
	fc.pruneLocked(now)
	fc.entries[arg.Seed] = fileCacheEntry{
		Response:  append(json.RawMessage(nil), arg.Response...),
		CreatedAt: now,
	}
	if fc.path == "" {
		return nil
	}

	data, err := json.Marshal(fc.entries)
	if err != nil {
		return err
	}
	tmp := fc.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, fc.path)
}
