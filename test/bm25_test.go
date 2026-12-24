package test

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"
)

func classicBM25(documents, terms []string) []bm25.Match {
	const k1, b = 1.2, 0.75
	frequencies := make([]map[string]int, len(documents))
	lengths := make([]int, len(documents))
	df := map[string]int{}
	total := 0
	for i, document := range documents {
		frequencies[i] = map[string]int{}
		tokens := bm25.Tokenize(document)
		lengths[i] = len(tokens)
		total += len(tokens)
		for _, token := range tokens {
			if frequencies[i][token] == 0 {
				df[token]++
			}
			frequencies[i][token]++
		}
	}
	average := float64(total) / float64(len(documents))
	var ranked []bm25.Match
	for i := range documents {
		score := 0.0
		for _, term := range terms {
			tf := float64(frequencies[i][term])
			if tf == 0 {
				continue
			}
			idf := math.Log(1 + (float64(len(documents))-float64(df[term])+0.5)/(float64(df[term])+0.5))
			score += idf * tf * (k1 + 1) / (tf + k1*(1-b+b*float64(lengths[i])/average))
		}
		if score > 0 {
			ranked = append(ranked, bm25.Match{Index: i, Score: score})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	return ranked
}

func TestBM25KeepsClassicRankingOnDocs(t *testing.T) {
	var documents []string
	err := filepath.WalkDir(filepath.Join("..", "docs"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		documents = append(documents, strings.Split(string(data), "\n## ")...)
		return err
	})
	if err != nil || len(documents) < 50 {
		t.Fatalf("read docs: %d sections, %v", len(documents), err)
	}
	for _, query := range []string{"tool output spill", "configure provider api key", "how do I resume a chat", "sandbox permissions web access", "compaction threshold tokens"} {
		terms := bm25.Tokenize(query)
		got, want := bm25.New(documents).Ranked(terms), classicBM25(documents, terms)
		if len(got) != len(want) {
			t.Fatalf("%q: %d matches, want %d", query, len(got), len(want))
		}
		for i := range got {
			if got[i].Index != want[i].Index || math.Abs(got[i].Score-want[i].Score) > 1e-9 {
				t.Fatalf("%q: rank %d is %+v, want %+v", query, i, got[i], want[i])
			}
		}
	}
}

func TestBM25FieldWeightsPreferNames(t *testing.T) {
	documents := [][]string{{"billing", "retry the parser now"}, {"parser", "retry the billing now"}, {"other", "nothing to see here"}}
	ranked := bm25.NewFields(documents, bm25.Options{Weights: []float64{2, 1}, B: bm25.DefaultB}).Ranked([]string{"parser"})
	if len(ranked) != 2 || ranked[0].Index != 1 {
		t.Fatalf("name match should rank first: %+v", ranked)
	}
}

func TestBM25DeltaKeepsLongMatchesRelevant(t *testing.T) {
	documents := [][]string{{"needle " + strings.Repeat("filler ", 2000)}, {"short text"}, {"another short text"}}
	plain := bm25.NewFields(documents, bm25.Options{Weights: []float64{1}, B: bm25.DefaultB}).Score(0, []string{"needle"})
	plus := bm25.NewFields(documents, bm25.Options{Weights: []float64{1}, B: bm25.DefaultB, Delta: 1}).Score(0, []string{"needle"})
	if plus < plain+0.5 {
		t.Fatalf("delta did not lift the long match: %f, %f", plain, plus)
	}
}

func TestTokenizeCodeKeepsAndSplitsIdentifiers(t *testing.T) {
	for input, want := range map[string][]string{
		"applyToolOutput(x)": {"applytooloutput", "apply", "tool", "output", "x"},
		"parse_HTTPServer":   {"parse_httpserver", "parse", "http", "server"},
		"order 4821":         {"order", "4821"},
	} {
		if got := bm25.TokenizeCode(input); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", input, got, want)
		}
	}
}
