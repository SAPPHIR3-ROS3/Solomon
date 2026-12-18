package docs

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"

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
