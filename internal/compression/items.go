package compression

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	minItems      = 5
	maxItems      = 15
	shortFieldMax = 40
)

type span struct {
	start int
	end   int
}

type array struct {
	span
	items []span
}

func Items(text string, query Query) (Result, bool) {
	saved := ReadableJSON(text)
	found, ok := largestArray(saved)
	if !ok || len(found.items) < minItems || found.end-found.start < MinBytes {
		return Result{}, false
	}
	size := len(found.items)
	texts := make([]string, size)
	records := make([]record, size)
	for i, item := range found.items {
		texts[i] = compactJSON(saved[item.start:item.end])
		records[i] = newRecord(texts[i])
	}
	limit := OptimalCount(texts, minItems, maxItems)
	chosen := newSelection(size)
	chosen.add(0)
	chosen.add(size - 1)
	for _, index := range errorItems(records) {
		chosen.add(index)
	}
	added := 0
	for _, index := range anomalies(records) {
		if added >= (limit+1)/2 {
			break
		}
		if chosen.add(index) {
			added++
		}
	}
	chosen.addReferences(texts, query, limit)
	documents, ranking := rankRecords(records)
	variant := chosen.fill(filler{limit: max(limit, chosen.count+minRelevant), sample: limit, documents: documents, texts: texts, ranking: ranking, query: query})
	if chosen.count == size {
		return Result{}, false
	}
	lines := chosen.render(texts, func(from, to int) string {
		first := lineAt(saved, found.items[from].start)
		last := lineAt(saved, found.items[to-1].end)
		return fmt.Sprintf("[... %d items omitted, lines %d-%d ...]", to-from, first, last)
	})
	body := joinLines(saved[:found.start]) + "[\n" + strings.Join(lines, "\n") + "\n]" + joinLines(saved[found.end:])
	return Result{Kind: KindItems, Variant: variant, Text: body, Saved: saved, Kept: chosen.count, Total: size}, true
}

func ReadableJSON(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.Contains(trimmed, "\n") {
		return text
	}
	var buffer bytes.Buffer
	if err := json.Indent(&buffer, []byte(trimmed), "", "  "); err != nil {
		return text
	}
	return buffer.String()
}

func compactJSON(text string) string {
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, []byte(text)); err != nil {
		return text
	}
	return buffer.String()
}

func joinLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "")
}

func lineAt(text string, offset int) int {
	return 1 + strings.Count(text[:offset], "\n")
}

func largestArray(text string) (array, bool) {
	var best array
	if err := collectArrays(json.NewDecoder(strings.NewReader(text)), &best); err != nil {
		return array{}, false
	}
	return best, len(best.items) > 0
}

func collectArrays(decoder *json.Decoder, best *array) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		for decoder.More() {
			if _, err := decoder.Token(); err != nil {
				return err
			}
			if err := collectArrays(decoder, best); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
	case json.Delim('['):
		current := array{span: span{start: int(decoder.InputOffset()) - 1}}
		for decoder.More() {
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return err
			}
			end := int(decoder.InputOffset())
			current.items = append(current.items, span{end - len(raw), end})
		}
		_, err = decoder.Token()
		current.end = int(decoder.InputOffset())
		if current.end-current.start > best.end-best.start {
			*best = current
		}
	}
	return err
}

type usage struct {
	count  int
	length int
	values map[string]bool
}

func (u *usage) identifies() bool {
	return u.length <= shortFieldMax*u.count && len(u.values)*10 >= u.count*9
}

func rankRecords(records []record) ([][]string, ranking) {
	usages := map[string]*usage{}
	for _, item := range records {
		for _, path := range item.paths {
			text, ok := item.values[path].(string)
			if !ok {
				continue
			}
			if usages[path] == nil {
				usages[path] = &usage{values: map[string]bool{}}
			}
			usages[path].count++
			usages[path].length += len(text)
			usages[path].values[text] = true
		}
	}
	documents := make([][]string, len(records))
	joined := make([]string, len(records))
	for i, item := range records {
		var identity, prose []string
		for _, path := range item.paths {
			text := scalarText(item.values[path])
			if found := usages[path]; found == nil || found.identifies() {
				identity = append(identity, text)
			} else {
				prose = append(prose, text)
			}
		}
		documents[i] = []string{strings.Join(identity, " "), strings.Join(prose, " ")}
		joined[i] = strings.Join(documents[i], " ")
	}
	chosen := fieldRanking(2, 1)
	if len(usages) < 2 {
		chosen = plainRanking()
		for i := range documents {
			documents[i] = []string{joined[i]}
		}
	}
	if unevenLengths(joined) {
		chosen = chosen.withLengthBonus()
	}
	return documents, chosen
}
