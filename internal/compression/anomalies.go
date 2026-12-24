package compression

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	deviationLimit  = 2.0
	structuralScore = 3.0
	maxStatusValues = 50
	maxStatusTop    = 5
	rareShare       = 10
	errorTextMax    = 200
)

var (
	errorWords = []string{"error", "exception", "failed", "failure", "critical", "fatal", "crash", "panic", "abort", "timeout", "denied", "rejected"}
	errorKeys  = []string{"error", "exception", "fail", "fatal", "crash", "panic"}
	emptyWords = []string{"", "0", "no", "none", "null", "false", "ok", "[]"}
)

type record struct {
	paths  []string
	values map[string]any
}

func newRecord(text string) record {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	item := record{values: map[string]any{}}
	var value any
	if err := decoder.Decode(&value); err != nil {
		value = text
	}
	item.collect("", value)
	slices.Sort(item.paths)
	return item
}

func (r *record) collect(path string, value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, inner := range typed {
			r.collect(path+"."+key, inner)
		}
		return
	case []any:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return
		}
		value = string(encoded)
	}
	r.paths = append(r.paths, path)
	r.values[path] = value
}

func scalarText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func containsAny(text string, words []string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(text, word) })
}

func errorItems(records []record) []int {
	flagged := map[string][]int{}
	found := make([]bool, len(records))
	for i, item := range records {
		for path, value := range item.values {
			text := strings.ToLower(strings.TrimSpace(scalarText(value)))
			if slices.Contains(emptyWords, text) {
				continue
			}
			marked := containsAny(strings.ToLower(path[strings.LastIndex(path, ".")+1:]), errorKeys)
			if _, isText := value.(string); isText {
				found[i] = found[i] || marked || len(text) <= errorTextMax && containsAny(text, errorWords)
			} else if marked {
				flagged[path] = append(flagged[path], i)
			}
		}
	}
	for _, indexes := range flagged {
		if len(indexes)*2 > len(records) {
			continue
		}
		for _, index := range indexes {
			found[index] = true
		}
	}
	var result []int
	for i, isError := range found {
		if isError {
			result = append(result, i)
		}
	}
	return result
}

func anomalies(records []record) []int {
	scores := make([]float64, len(records))
	raise := func(index int, score float64) { scores[index] = max(scores[index], score) }
	holders := map[string][]int{}
	for i, item := range records {
		for _, path := range item.paths {
			holders[path] = append(holders[path], i)
		}
	}
	for path, indexes := range holders {
		if len(indexes)*5 < len(records) {
			for _, index := range indexes {
				raise(index, structuralScore)
			}
		}
		if len(indexes)*5 >= len(records)*4 {
			for _, index := range rareStatuses(records, path, indexes) {
				raise(index, structuralScore)
			}
		}
		raiseDeviations(records, path, indexes, raise)
	}
	var result []int
	for i, score := range scores {
		if score > 0 {
			result = append(result, i)
		}
	}
	slices.SortStableFunc(result, func(a, b int) int { return cmp.Compare(scores[b], scores[a]) })
	return result
}

func raiseDeviations(records []record, path string, indexes []int, raise func(int, float64)) {
	var numbers []float64
	var owners []int
	total := 0.0
	for _, index := range indexes {
		number, ok := records[index].values[path].(json.Number)
		if !ok {
			continue
		}
		value, err := number.Float64()
		if err != nil {
			continue
		}
		numbers = append(numbers, value)
		owners = append(owners, index)
		total += value
	}
	if len(numbers) < minItems {
		return
	}
	mean := total / float64(len(numbers))
	variance := 0.0
	for _, value := range numbers {
		variance += (value - mean) * (value - mean)
	}
	deviation := math.Sqrt(variance / float64(len(numbers)))
	if deviation == 0 {
		return
	}
	for i, value := range numbers {
		if distance := math.Abs(value-mean) / deviation; distance > deviationLimit {
			raise(owners[i], distance)
		}
	}
}

func rareStatuses(records []record, path string, indexes []int) []int {
	counts := map[string]int{}
	for _, index := range indexes {
		counts[scalarText(records[index].values[path])]++
	}
	if len(counts) < 2 || len(counts) > maxStatusValues {
		return nil
	}
	values := make([]string, 0, len(counts))
	for value := range counts {
		values = append(values, value)
	}
	slices.SortFunc(values, func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
	common := map[string]bool{}
	covered := 0
	for _, value := range values {
		if covered*5 >= len(indexes)*4 {
			break
		}
		covered += counts[value]
		common[value] = true
	}
	if len(common) > maxStatusTop {
		return nil
	}
	var rare []int
	for _, index := range indexes {
		value := scalarText(records[index].values[path])
		if !common[value] && counts[value] <= max(1, len(indexes)/rareShare) {
			rare = append(rare, index)
		}
	}
	return rare
}
