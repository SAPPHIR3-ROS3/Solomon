package docs

import "solomon/internal/bm25"

func BestTextMatches(documents []string, query string, limit int) []int {
	if limit <= 0 {
		return nil
	}
	ranked := bm25.New(documents).Ranked(bm25.Tokenize(query))
	matches := make([]int, min(limit, len(ranked)))
	for i := range matches {
		matches[i] = ranked[i].Index
	}
	return matches
}
