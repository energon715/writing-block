package keywords

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// MockSource serves realistic keyword expansions from a JSON fixture file
// and dynamically synthesizes Russian informational/commercial long-tails for any unseen seed.
type MockSource struct {
	fixtures map[string][]Keyword
}

func NewMockSource(fixturesPath string) *MockSource {
	m := &MockSource{
		fixtures: make(map[string][]Keyword),
	}
	if fixturesPath != "" {
		if data, err := os.ReadFile(fixturesPath); err == nil {
			var raw map[string][]Keyword
			if err := json.Unmarshal(data, &raw); err == nil {
				for k, v := range raw {
					m.fixtures[normalizePhrase(k)] = v
				}
			}
		}
	}
	return m
}

func (m *MockSource) Expand(_ context.Context, seeds []string) ([]Keyword, error) {
	merged := make(map[string]int)
	add := func(phrase string, shows int) {
		p := normalizePhrase(phrase)
		if p == "" || shows <= 0 {
			return
		}
		if prev, ok := merged[p]; !ok || shows > prev {
			merged[p] = shows
		}
	}

	for _, rawSeed := range seeds {
		seed := normalizePhrase(rawSeed)
		if seed == "" {
			continue
		}

		// Exact or partial match in fixtures.
		matched := false
		if list, ok := m.fixtures[seed]; ok {
			for _, kw := range list {
				add(kw.Phrase, kw.Shows)
			}
			matched = true
		} else {
			for fk, list := range m.fixtures {
				if strings.Contains(seed, fk) || strings.Contains(fk, seed) {
					for _, kw := range list {
						add(kw.Phrase, kw.Shows)
					}
					matched = true
				}
			}
		}

		// Synthesize plausible Russian SEO tail queries if not in fixture file.
		if !matched {
			add(seed, 1450)
			add(fmt.Sprintf("как выбрать %s", seed), 420)
			add(fmt.Sprintf("%s пошаговая инструкция", seed), 260)
			add(fmt.Sprintf("%s советы специалистов", seed), 185)
			add(fmt.Sprintf("%s плюсы и минусы", seed), 310)
			add(fmt.Sprintf("%s частые ошибки", seed), 95)
			add(fmt.Sprintf("%s цена", seed), 890)
		}
	}

	out := make([]Keyword, 0, len(merged))
	for phrase, shows := range merged {
		out = append(out, Keyword{Phrase: phrase, Shows: shows})
	}
	return out, nil
}
