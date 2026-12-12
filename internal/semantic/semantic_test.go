package semantic

import (
	"context"
	"testing"

	"writing-block/internal/llm"
)

func TestClassifyFrequency(t *testing.T) {
	if g := ClassifyFrequency(5000, 1000, 100); g != FreqHigh {
		t.Fatalf("got %q, want high", g)
	}
	if g := ClassifyFrequency(350, 1000, 100); g != FreqMid {
		t.Fatalf("got %q, want mid", g)
	}
	if g := ClassifyFrequency(45, 1000, 100); g != FreqLow {
		t.Fatalf("got %q, want low", g)
	}
}

func TestComputeScore_PrefersInformationalMidFreq(t *testing.T) {
	infoMid := ComputeScore(400, 10000, FreqMid, IntentInformational, 0.7)
	navHigh := ComputeScore(10000, 10000, FreqHigh, IntentNavigational, 0.7)
	if infoMid <= navHigh {
		t.Fatalf("expected informational mid-freq (%v) > navigational high-freq (%v)", infoMid, navHigh)
	}
}

func TestClusterKeywords_GroupsSimilarAndSeparatesDifferent(t *testing.T) {
	emb := llm.NewLocalHashEmbedder()
	phrases := []string{
		"уход за зубными имплантами",
		"как ухаживать за зубными имплантами",
		"ремонт кофемашин в москве",
	}
	vecs, err := emb.Embed(context.Background(), phrases)
	if err != nil {
		t.Fatalf("embed error: %v", err)
	}

	items := []ScoredKeyword{
		{ID: 1, Phrase: phrases[0], Shows: 430, FreqGroup: FreqMid, Intent: IntentInformational, Score: 0.85, Embedding: vecs[0]},
		{ID: 2, Phrase: phrases[1], Shows: 380, FreqGroup: FreqMid, Intent: IntentInformational, Score: 0.80, Embedding: vecs[1]},
		{ID: 3, Phrase: phrases[2], Shows: 250, FreqGroup: FreqMid, Intent: IntentInformational, Score: 0.75, Embedding: vecs[2]},
	}

	clusters := ClusterKeywords(items, 0.35)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters, got %d: %+v", len(clusters), clusters)
	}
	if len(clusters[0].Keywords) != 2 {
		t.Fatalf("expected first cluster to contain 2 dental implant phrases, got %d", len(clusters[0].Keywords))
	}
}
