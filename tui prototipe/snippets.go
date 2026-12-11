package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed snippets.json
var snippetTokens []byte

type snippetExample struct {
	Language string
	Rows     [][]struct{ Content, Color string }
}

var snippetExamples = loadSnippetExamples()

func loadSnippetExamples() []snippetExample {
	var examples []snippetExample
	if err := json.Unmarshal(snippetTokens, &examples); err != nil {
		panic(err)
	}
	return examples
}

func snippetGallery(width int, expanded bool) string {
	var cards []string
	for _, snippet := range snippetExamples {
		var rows []string
		if expanded {
			for _, tokens := range snippet.Rows {
				var row strings.Builder
				for _, token := range tokens {
					row.WriteString(highlightExact(token.Content, token.Color))
				}
				rows = append(rows, row.String())
			}
		}
		cards = append(cards, titledInsetToolCard(rows, max(1, width-5), "", snippet.Language))
	}
	return strings.Join(cards, "\n\n")
}
