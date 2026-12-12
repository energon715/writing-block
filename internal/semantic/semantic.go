package semantic

import (
	"math"
	"sort"

	"writing-block/internal/llm"
)

const (
	FreqHigh = "high"
	FreqMid  = "mid"
	FreqLow  = "low"

	IntentInformational = "informational"
	IntentCommercial    = "commercial"
	IntentNavigational  = "navigational"
)

type ScoredKeyword struct {
	ID         int64
	Phrase     string
	Shows      int
	FreqGroup  string
	Intent     string
	Score      float64
	IsExcluded bool
	Embedding  []float32
}

type Cluster struct {
	Name        string
	Intent      string
	Score       float64
	MainKeyword ScoredKeyword
	Keywords    []ScoredKeyword
	Centroid    []float32
}

// ClassifyFrequency maps monthly shows to high (ВЧ), mid (СЧ), or low (НЧ).
func ClassifyFrequency(shows, highThreshold, midThreshold int) string {
	if shows >= highThreshold {
		return FreqHigh
	}
	if shows >= midThreshold {
		return FreqMid
	}
	return FreqLow
}

// ComputeScore calculates keyword importance in [0..1] combining:
//   - 0.35 * frequency priority (favoring mid & low frequency with log volume smoothing)
//   - 0.35 * intent priority (informational > commercial > navigational)
//   - 0.30 * semantic relevance to the site content
func ComputeScore(shows, maxShows int, freqGroup, intent string, siteSimilarity float64) float64 {
	var freqBase float64
	switch freqGroup {
	case FreqMid:
		freqBase = 1.0
	case FreqLow:
		freqBase = 0.85
	default: // high frequency is harder to rank for
		freqBase = 0.45
	}

	volFactor := 0.5
	if shows > 0 && maxShows > 0 {
		volFactor = math.Log1p(float64(shows)) / math.Log1p(float64(maxShows))
		if volFactor > 1.0 {
			volFactor = 1.0
		}
	}
	freqComponent := 0.7*freqBase + 0.3*volFactor

	var intentComponent float64
	switch intent {
	case IntentInformational:
		intentComponent = 1.0
	case IntentCommercial:
		intentComponent = 0.55
	case IntentNavigational:
		intentComponent = 0.10
	default:
		intentComponent = 0.60
	}

	rel := siteSimilarity
	if rel < 0 {
		rel = 0
	}
	if rel > 1 {
		rel = 1
	}

	score := 0.35*freqComponent + 0.35*intentComponent + 0.30*rel
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return math.Round(score*1000) / 1000
}

// CosineSimilarity computes cosine similarity in [-1..1] between two float32 vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		av := float64(a[i])
		bv := float64(b[i])
		dot += av * bv
		normA += av * av
		normB += bv * bv
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// MeanVector computes the L2-normalized centroid of a slice of vectors.
func MeanVector(vecs [][]float32) []float32 {
	if len(vecs) == 0 {
		return nil
	}
	dim := len(vecs[0])
	sum := make([]float32, dim)
	count := 0
	for _, v := range vecs {
		if len(v) != dim {
			continue
		}
		for i := range v {
			sum[i] += v[i]
		}
		count++
	}
	if count == 0 {
		return nil
	}
	return llm.NormalizeVectorDim(sum, dim)
}

// ClusterKeywords groups non-excluded keywords greedily by cosine similarity to cluster centroids.
func ClusterKeywords(items []ScoredKeyword, similarityThreshold float64) []Cluster {
	active := make([]ScoredKeyword, 0, len(items))
	for _, it := range items {
		if !it.IsExcluded {
			active = append(active, it)
		}
	}
	if len(active) == 0 {
		return nil
	}

	// Highest-scoring keywords seed clusters first.
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].Score != active[j].Score {
			return active[i].Score > active[j].Score
		}
		return active[i].Shows > active[j].Shows
	})

	type builder struct {
		keywords []ScoredKeyword
		sum      []float32
		centroid []float32
	}

	var builders []builder

	for _, kw := range active {
		bestIdx := -1
		bestSim := similarityThreshold

		for i := range builders {
			sim := CosineSimilarity(kw.Embedding, builders[i].centroid)
			if sim >= bestSim {
				bestSim = sim
				bestIdx = i
			}
		}

		if bestIdx == -1 {
			embCopy := append([]float32(nil), kw.Embedding...)
			builders = append(builders, builder{
				keywords: []ScoredKeyword{kw},
				sum:      embCopy,
				centroid: append([]float32(nil), kw.Embedding...),
			})
		} else {
			b := &builders[bestIdx]
			b.keywords = append(b.keywords, kw)
			if len(kw.Embedding) > 0 && len(b.sum) == len(kw.Embedding) {
				for d, v := range kw.Embedding {
					b.sum[d] += v
				}
				b.centroid = llm.NormalizeVectorDim(b.sum, len(b.sum))
			}
		}
	}

	clusters := make([]Cluster, 0, len(builders))
	for _, b := range builders {
		mainKW := b.keywords[0]
		intentWeight := map[string]float64{}
		var scoreSum float64
		for _, k := range b.keywords {
			scoreSum += k.Score
			intentWeight[k.Intent] += k.Score
		}

		dominantIntent := mainKW.Intent
		var bestW float64
		for intent, w := range intentWeight {
			if w > bestW {
				bestW = w
				dominantIntent = intent
			}
		}
		if dominantIntent == "" {
			dominantIntent = IntentInformational
		}

		avgScore := scoreSum / float64(len(b.keywords))
		// Favor clusters with strong main keyword and multiple supporting keywords.
		clusterScore := mainKW.Score*0.6 + avgScore*0.25 + math.Min(0.15, math.Log1p(float64(len(b.keywords)))*0.08)

		clusters = append(clusters, Cluster{
			Name:        mainKW.Phrase,
			Intent:      dominantIntent,
			Score:       math.Round(clusterScore*1000) / 1000,
			MainKeyword: mainKW,
			Keywords:    b.keywords,
			Centroid:    b.centroid,
		})
	}

	sort.SliceStable(clusters, func(i, j int) bool {
		return clusters[i].Score > clusters[j].Score
	})

	return clusters
}
