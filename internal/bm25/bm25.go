package bm25

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

const (
	k1 = 1.2
	b  = 0.75
)

func Tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

type Corpus struct {
	n        int
	avgdl    float64
	docLen   []int
	df       map[string]int
	termFreq []map[string]int
}

type Match struct {
	Index int
	Score float64
}

func New(documents []string) *Corpus {
	n := len(documents)
	c := &Corpus{n: n, df: map[string]int{}, docLen: make([]int, n), termFreq: make([]map[string]int, n), avgdl: 1}
	sumdl := 0
	for i, raw := range documents {
		toks := Tokenize(raw)
		c.docLen[i] = len(toks)
		sumdl += len(toks)
		f := map[string]int{}
		for _, t := range toks {
			if f[t] == 0 {
				c.df[t]++
			}
			f[t]++
		}
		c.termFreq[i] = f
	}
	if sumdl > 0 {
		c.avgdl = float64(sumdl) / float64(n)
	}
	return c
}

func (c *Corpus) idf(term string) float64 {
	df := float64(c.df[term])
	return math.Log(1 + (float64(c.n)-df+0.5)/(df+0.5))
}

func (c *Corpus) Score(doc int, terms []string) float64 {
	if doc < 0 || doc >= c.n {
		return 0
	}
	dl := float64(c.docLen[doc])
	score := 0.0
	for _, t := range terms {
		ft := float64(c.termFreq[doc][t])
		if ft == 0 {
			continue
		}
		score += c.idf(t) * ft * (k1 + 1) / (ft + k1*(1-b+b*dl/c.avgdl))
	}
	return score
}

func (c *Corpus) Ceiling(terms []string) float64 {
	var sum float64
	for _, t := range terms {
		if c.df[t] > 0 {
			sum += c.idf(t) * (k1 + 1)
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
		if s := c.Score(i, terms); s > 0 {
			out = append(out, Match{Index: i, Score: s})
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
