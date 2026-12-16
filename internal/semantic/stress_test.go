//go:build integration

package semantic

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"writing-block/internal/llm"
)

func TestStress_EdgeCasesAnd500KeywordsPerformance(t *testing.T) {
	// 1. Empty & single & all-excluded inputs must never panic or return NaN.
	if res := ClusterKeywords(nil, 0.6); len(res) != 0 {
		t.Fatalf("expected 0 clusters for nil input, got %d", len(res))
	}

	allExcluded := []ScoredKeyword{
		{ID: 1, Phrase: "test", Shows: 0, Score: 0.1, IsExcluded: true},
	}
	if res := ClusterKeywords(allExcluded, 0.6); len(res) != 0 {
		t.Fatalf("expected 0 clusters when all excluded, got %d", len(res))
	}

	// 2. Extreme shows & similarity values must keep score in [0..1] without NaN/Inf.
	for _, tc := range []struct {
		shows, max int
		freq, intn string
		sim        float64
	}{
		{0, 0, FreqLow, IntentInformational, 0},
		{-10, 100, FreqMid, "unknown", -5.0},
		{10_000_000, 100, FreqHigh, IntentCommercial, 99.0},
		{1, 1, FreqLow, IntentNavigational, 0.5},
	} {
		s := ComputeScore(tc.shows, tc.max, tc.freq, tc.intn, tc.sim)
		if math.IsNaN(s) || math.IsInf(s, 0) || s < 0 || s > 1 {
			t.Fatalf("invalid score %v for %+v", s, tc)
		}
	}

	// 3. Zero-vector cosine similarity must return 0 (no NaN divide-by-zero).
	zero := make([]float32, llm.VectorDimensions)
	if sim := CosineSimilarity(zero, zero); math.IsNaN(sim) || sim != 0 {
		t.Fatalf("expected 0 for zero vectors, got %v", sim)
	}

	// 4. Stress performance: 500 keywords x 1536 dims should cluster well under 1 second.
	emb := llm.NewLocalHashEmbedder()
	topics := []string{"имплантация зубов", "ремонт кофемашин", "установка окон", "доставка цветов", "ремонт ноутбуков"}
	phrases := make([]string, 500)
	for i := 0; i < 500; i++ {
		phrases[i] = fmt.Sprintf("%s вариант %d советы выбор цена", topics[i%len(topics)], i/len(topics))
	}
	vecs, err := emb.Embed(context.Background(), phrases)
	if err != nil {
		t.Fatalf("embed 500 phrases: %v", err)
	}

	items := make([]ScoredKeyword, 500)
	for i := 0; i < 500; i++ {
		items[i] = ScoredKeyword{
			ID:        int64(i + 1),
			Phrase:    phrases[i],
			Shows:     50 + i*10,
			FreqGroup: ClassifyFrequency(50+i*10, 1000, 100),
			Intent:    IntentInformational,
			Score:     0.5 + float64(i%50)/100.0,
			Embedding: vecs[i],
		}
	}

	start := time.Now()
	clusters := ClusterKeywords(items, 0.55)
	elapsed := time.Since(start)
	if len(clusters) == 0 {
		t.Fatal("expected non-empty clusters for 500 keywords")
	}
	if elapsed > 2*time.Second {
		t.Errorf("clustering 500 keywords took too long: %v", elapsed)
	}
	t.Logf("clustered 500x1536 keywords into %d clusters in %v", len(clusters), elapsed)
}
