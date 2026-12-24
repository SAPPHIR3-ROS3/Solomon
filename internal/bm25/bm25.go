package bm25

import (
	"math"
	"sort"
)

const (
	k1       = 1.2
	DefaultB = 0.75
)

type Options struct {
	Weights  []float64
	B        float64
	Delta    float64
	Tokenize func(string) []string
}

type Corpus struct {
	n        int
	options  Options
	avgdl    []float64
	docLen   [][]int
	df       map[string]int
	termFreq [][]map[string]int
}

type Match struct {
	Index int
	Score float64
}

func New(documents []string) *Corpus {
	fields := make([][]string, len(documents))
	for i, document := range documents {
		fields[i] = []string{document}
	}
	return NewFields(fields, Options{Weights: []float64{1}, B: DefaultB})
}

func NewFields(documents [][]string, options Options) *Corpus {
	if options.Tokenize == nil {
		options.Tokenize = Tokenize
	}
	n, width := len(documents), len(options.Weights)
	c := &Corpus{n: n, options: options, avgdl: make([]float64, width), docLen: make([][]int, n), df: map[string]int{}, termFreq: make([][]map[string]int, n)}
	totals := make([]int, width)
	for i, fields := range documents {
		c.docLen[i] = make([]int, width)
		c.termFreq[i] = make([]map[string]int, width)
		seen := map[string]bool{}
		for f := range min(width, len(fields)) {
			tokens := options.Tokenize(fields[f])
			c.docLen[i][f] = len(tokens)
			totals[f] += len(tokens)
			frequency := map[string]int{}
			for _, token := range tokens {
				if !seen[token] {
					seen[token] = true
					c.df[token]++
				}
				frequency[token]++
			}
			c.termFreq[i][f] = frequency
		}
	}
	for f, total := range totals {
		c.avgdl[f] = 1
		if total > 0 {
			c.avgdl[f] = float64(total) / float64(n)
		}
	}
	return c
}

func (c *Corpus) Frequency(term string) int {
	return c.df[term]
}

func (c *Corpus) idf(term string) float64 {
	df := float64(c.df[term])
	return math.Log(1 + (float64(c.n)-df+0.5)/(df+0.5))
}

func (c *Corpus) Score(doc int, terms []string) float64 {
	if doc < 0 || doc >= c.n {
		return 0
	}
	score := 0.0
	for _, term := range terms {
		frequency := 0.0
		for f, weight := range c.options.Weights {
			count := float64(c.termFreq[doc][f][term])
			if count == 0 {
				continue
			}
			length := 1 - c.options.B + c.options.B*float64(c.docLen[doc][f])/c.avgdl[f]
			frequency += weight * count / length
		}
		if frequency == 0 {
			continue
		}
		score += c.idf(term) * (frequency*(k1+1)/(frequency+k1) + c.options.Delta)
	}
	return score
}

func (c *Corpus) Ceiling(terms []string) float64 {
	var sum float64
	for _, term := range terms {
		if c.df[term] > 0 {
			sum += c.idf(term) * (k1 + 1 + c.options.Delta)
		}
	}
	return sum
}

func (c *Corpus) Ranked(terms []string) []Match {
	if len(terms) == 0 {
		return nil
	}
	var out []Match
	for i := 0; i < c.n; i++ {
		if score := c.Score(i, terms); score > 0 {
			out = append(out, Match{Index: i, Score: score})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func Normalize(raw, ceil float64) float64 {
	if raw <= 0 || ceil <= 0 {
		return 0
	}
	return min(raw/ceil, 1)
}
