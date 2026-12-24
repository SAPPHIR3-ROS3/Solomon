package compression

import (
	"cmp"
	"slices"
	"strings"
)

const (
	sampledLines = 20
	minLineBytes = 12
)

type Piece struct {
	Text     string
	Query    Query
	Verbatim bool
}

type Segment struct {
	Text       string
	Result     Result
	Compressed bool
}

func Segments(output string, pieces []Piece, query Query) []Segment {
	type region struct {
		span
		piece Piece
	}
	var regions []region
	for _, piece := range pieces {
		piece.Text = strings.TrimSpace(piece.Text)
		if len(piece.Text) < MinBytes {
			continue
		}
		for start := 0; start < len(output); {
			index := strings.Index(output[start:], piece.Text)
			if index < 0 {
				break
			}
			found := span{start + index, start + index + len(piece.Text)}
			overlaps := func(other region) bool { return found.start < other.end && other.start < found.end }
			if !slices.ContainsFunc(regions, overlaps) {
				regions = append(regions, region{found, piece})
				break
			}
			start = found.start + 1
		}
	}
	if len(regions) == 0 {
		if comesFromVerbatim(output, pieces) {
			return []Segment{{Text: output}}
		}
		return []Segment{newSegment(output, query)}
	}
	slices.SortFunc(regions, func(a, b region) int { return cmp.Compare(a.start, b.start) })
	var segments []Segment
	next := 0
	for _, found := range regions {
		if found.start > next {
			segments = append(segments, Segment{Text: output[next:found.start]})
		}
		text := output[found.start:found.end]
		if found.piece.Verbatim {
			segments = append(segments, Segment{Text: text})
		} else {
			segments = append(segments, newSegment(text, found.piece.Query))
		}
		next = found.end
	}
	if next < len(output) {
		segments = append(segments, Segment{Text: output[next:]})
	}
	return segments
}

func newSegment(text string, query Query) Segment {
	result, ok := Compress(text, query)
	return Segment{Text: text, Result: result, Compressed: ok}
}

func comesFromVerbatim(output string, pieces []Piece) bool {
	var lines []string
	for line := range strings.Lines(output) {
		if line = strings.TrimSpace(line); len(line) >= minLineBytes {
			lines = append(lines, line)
		}
	}
	lines = sampleTexts(lines, sampledLines)
	found := 0
	for _, line := range lines {
		if slices.ContainsFunc(pieces, func(piece Piece) bool { return piece.Verbatim && strings.Contains(piece.Text, line) }) {
			found++
		}
	}
	return found > 0 && found*2 >= len(lines)
}
