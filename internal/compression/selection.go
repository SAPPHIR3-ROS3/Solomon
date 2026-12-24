package compression

import (
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"
)

const (
	relevanceFloor = 0.25
	commonShare    = 3
	minRelevant    = 3

	VariantUniform   = "uniform"
	VariantBM25      = "bm25"
	VariantBM25F     = "bm25f"
	VariantBM25Plus  = "bm25+"
	VariantBM25FPlus = "bm25f+"
)

type selection struct {
	keep       []bool
	count      int
	groups     []int
	groupLimit int
	groupCount map[int]int
}

func newSelection(size int) *selection {
	return &selection{keep: make([]bool, size)}
}

func newGroupedSelection(groups []int, limit int) *selection {
	return &selection{keep: make([]bool, len(groups)), groups: groups, groupLimit: limit, groupCount: map[int]int{}}
}

func (s *selection) add(index int) bool {
	if index < 0 || index >= len(s.keep) || s.keep[index] {
		return false
	}
	if s.groups != nil {
		if s.groupCount[s.groups[index]] >= s.groupLimit {
			return false
		}
		s.groupCount[s.groups[index]]++
	}
	s.keep[index] = true
	s.count++
	return true
}

func (s *selection) closeGaps(texts []string, longest int) {
	for i := 1; i+1 < len(s.keep); i++ {
		if s.keep[i-1] && s.keep[i+1] && len(texts[i]) <= longest {
			s.add(i)
		}
	}
}

func (s *selection) render(texts []string, omitted func(from, to int) string) []string {
	var lines []string
	for i := 0; i < len(texts); {
		if s.keep[i] {
			lines = append(lines, texts[i])
			i++
			continue
		}
		from := i
		for i < len(texts) && !s.keep[i] {
			i++
		}
		lines = append(lines, omitted(from, i))
	}
	return lines
}

func (s *selection) addReferences(texts []string, query Query, limit int) {
	for _, reference := range query.references() {
		var matches []int
		for i, text := range texts {
			if mentions(text, reference) {
				matches = append(matches, i)
			}
			if len(matches) > limit {
				break
			}
		}
		if len(matches) > limit {
			continue
		}
		for _, index := range matches {
			s.add(index)
		}
	}
}

type filler struct {
	limit     int
	sample    int
	documents [][]string
	texts     []string
	ranking   ranking
	query     Query
}

func (s *selection) fill(f filler) string {
	if s.count >= f.limit {
		return ""
	}
	seen := map[string]bool{}
	for i, kept := range s.keep {
		if kept {
			seen[f.texts[i]] = true
		}
	}
	add := func(index int) bool {
		if seen[f.texts[index]] || !s.add(index) {
			return false
		}
		seen[f.texts[index]] = true
		return true
	}
	variant := ""
	corpus := f.ranking.corpus(f.documents)
	terms := slices.DeleteFunc(f.query.terms(), func(term string) bool { return corpus.Frequency(term)*commonShare > len(f.texts) })
	matches := corpus.Ranked(terms)
	for _, match := range matches {
		if s.count >= f.limit || match.Score < matches[0].Score*relevanceFloor {
			break
		}
		if add(match.Index) {
			variant = f.ranking.name
		}
	}
	for _, index := range spread(len(f.texts)) {
		if s.count >= min(f.limit, f.sample) {
			break
		}
		if add(index) && variant == "" {
			variant = VariantUniform
		}
	}
	return variant
}

func spread(size int) []int {
	order := make([]int, 0, size)
	seen := make([]bool, size)
	for parts := 2; len(order) < size && parts <= size*2; parts *= 2 {
		for i := 1; i < parts; i += 2 {
			index := i * size / parts
			if !seen[index] {
				seen[index] = true
				order = append(order, index)
			}
		}
	}
	for i := range seen {
		if !seen[i] {
			order = append(order, i)
		}
	}
	return order
}

type ranking struct {
	name    string
	options bm25.Options
}

func (r ranking) corpus(documents [][]string) *bm25.Corpus {
	return bm25.NewFields(documents, r.options)
}

func plainRanking() ranking {
	return ranking{VariantBM25, bm25.Options{Weights: []float64{1}, B: bm25.DefaultB, Tokenize: bm25.TokenizeCode}}
}

func fieldRanking(weights ...float64) ranking {
	return ranking{VariantBM25F, bm25.Options{Weights: weights, B: bm25.DefaultB, Tokenize: bm25.TokenizeCode}}
}

func (r ranking) withLengthBonus() ranking {
	r.options.Delta = 1
	r.name += "+"
	return r
}

func unevenLengths(texts []string) bool {
	if len(texts) == 0 {
		return false
	}
	lengths := make([]int, len(texts))
	for i, text := range texts {
		lengths[i] = len(text)
	}
	slices.Sort(lengths)
	return lengths[len(lengths)-1] > 5*max(1, lengths[len(lengths)/2])
}
