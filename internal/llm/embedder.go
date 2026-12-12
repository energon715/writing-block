package llm

import (
	"context"
	"hash/fnv"
	"log/slog"
	"strings"
	"unicode"
)

// LocalHashEmbedder builds deterministic 1536-dim normalized feature-hashed embeddings
// from word tokens and character 3-grams. It requires no external API and handles
// Russian/English lexical similarity reliably as an offline or fallback embedder.
type LocalHashEmbedder struct{}

func NewLocalHashEmbedder() *LocalHashEmbedder {
	return &LocalHashEmbedder{}
}

func (e *LocalHashEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = hashEmbed(text, VectorDimensions)
	}
	return out, nil
}

func hashEmbed(text string, dim int) []float32 {
	vec := make([]float32, dim)
	cleaned := strings.ToLower(strings.TrimSpace(text))
	if cleaned == "" {
		return vec
	}

	words := strings.FieldsFunc(cleaned, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	for _, w := range words {
		runes := []rune(w)
		if len(runes) < 2 {
			continue
		}
		// Whole word feature (higher weight)
		addFeature(vec, "w:"+w, 2.0)

		// Word stem prefix (first 5 runes for Russian inflections)
		if len(runes) >= 5 {
			addFeature(vec, "s:"+string(runes[:5]), 1.5)
		}

		// Character 3-grams
		padded := "^" + w + "$"
		pr := []rune(padded)
		for i := 0; i+3 <= len(pr); i++ {
			addFeature(vec, "g:"+string(pr[i:i+3]), 1.0)
		}
	}

	return NormalizeVectorDim(vec, dim)
}

func addFeature(vec []float32, token string, weight float32) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(token))
	sum := h.Sum64()
	idx := int(sum % uint64(len(vec)))
	sign := float32(1.0)
	if (sum>>63)&1 == 1 {
		sign = -1.0
	}
	vec[idx] += sign * weight
}

// FallbackEmbedder tries embedders in order until one succeeds.
type FallbackEmbedder struct {
	embedders []Embedder
}

func NewFallbackEmbedder(embedders ...Embedder) *FallbackEmbedder {
	valid := make([]Embedder, 0, len(embedders))
	for _, e := range embedders {
		if e != nil {
			valid = append(valid, e)
		}
	}
	return &FallbackEmbedder{embedders: valid}
}

func (f *FallbackEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var lastErr error
	for i, emb := range f.embedders {
		vecs, err := emb.Embed(ctx, texts)
		if err == nil {
			return vecs, nil
		}
		lastErr = err
		slog.Warn("embedder failed, trying fallback", "index", i, "error", err)
	}
	return nil, lastErr
}
