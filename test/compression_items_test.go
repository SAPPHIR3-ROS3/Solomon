package test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/compression"
)

var omittedItems = regexp.MustCompile(`^\[\.\.\. (\d+) items omitted, lines (\d+)-(\d+) \.\.\.\]$`)

func serviceItems(count int, change func(int, map[string]any)) []map[string]any {
	items := make([]map[string]any, count)
	for i := range items {
		items[i] = map[string]any{
			"id":      fmt.Sprintf("svc-%04d", i),
			"status":  "running",
			"latency": 20 + i%5,
			"summary": fmt.Sprintf("Service number %d answers requests for region %d", i, i%7),
		}
		if change != nil {
			change(i, items[i])
		}
	}
	return items
}

func encodeItems(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func requireItems(t *testing.T, text string, query compression.Query) compression.Result {
	t.Helper()
	result, ok := compression.Compress(text, query)
	if !ok || result.Kind != compression.KindItems {
		t.Fatalf("expected a compressed array, got ok=%v kind=%q", ok, result.Kind)
	}
	return result
}

func TestCompressionSizerFollowsVariety(t *testing.T) {
	same := make([]string, 200)
	varied := make([]string, 200)
	for i := range same {
		same[i] = "health check answered ok"
		varied[i] = fmt.Sprintf("%x alpha%d beta%d gamma%d", i*7919, i*31, i*17, i*13)
	}
	if got := compression.OptimalCount(same, 5, 100); got != 5 {
		t.Fatalf("repeated items: got %d, want 5", got)
	}
	if got := compression.OptimalCount(varied, 5, 100); got != 100 {
		t.Fatalf("varied items: got %d, want 100", got)
	}
	if got := compression.OptimalCount(varied[:6], 2, 100); got != 6 {
		t.Fatalf("few items: got %d, want 6", got)
	}
}

func TestCompressionItemsKeepWhatMatters(t *testing.T) {
	items := serviceItems(200, func(i int, item map[string]any) {
		switch i {
		case 40, 41, 42:
			item["summary"] = "Connection failed while reading"
		case 77:
			item["latency"] = 9000
		case 90:
			item["status"] = "degraded"
		case 120:
			item["note"] = "only here"
		}
	})
	text := encodeItems(t, items)
	result := requireItems(t, text, compression.Query{Message: "controlla svc-0133"})
	for _, index := range []int{0, 40, 41, 42, 77, 90, 120, 133, 199} {
		if !strings.Contains(result.Text, fmt.Sprintf("svc-%04d", index)) {
			t.Errorf("item %d is missing", index)
		}
	}
	if result.Kept > 25 || len(result.Text)*4 > len(text) {
		t.Fatalf("kept %d items and %d of %d bytes", result.Kept, len(result.Text), len(text))
	}
}

func TestCompressionItemsUseTheQuery(t *testing.T) {
	items := serviceItems(200, func(i int, item map[string]any) {
		if i == 150 {
			item["summary"] = "Rebuilds the invoice ledger every night"
		}
	})
	result := requireItems(t, encodeItems(t, items), compression.Query{Intent: "Find what rebuilds the ledger"})
	if !strings.Contains(result.Text, "svc-0150") || result.Variant != compression.VariantBM25F {
		t.Fatalf("variant %q, text %s", result.Variant, result.Text)
	}
}

func TestCompressionItemsNeverDropErrors(t *testing.T) {
	items := serviceItems(100, func(i int, item map[string]any) {
		if i%3 == 0 {
			item["error"] = fmt.Sprintf("code %d", i)
		}
	})
	result := requireItems(t, encodeItems(t, items), compression.Query{})
	for i := 0; i < 100; i += 3 {
		if !strings.Contains(result.Text, fmt.Sprintf("\"code %d\"", i)) {
			t.Errorf("error %d is missing", i)
		}
	}
}

func TestCompressionItemsIgnoreMentionsInLongText(t *testing.T) {
	items := serviceItems(100, func(i int, item map[string]any) {
		item["body"] = fmt.Sprintf("Entry %d. %s", i, strings.Repeat("This page explains what an error is. ", 10))
		if i == 60 {
			item["body"] = "Request failed"
		}
	})
	result := requireItems(t, encodeItems(t, items), compression.Query{})
	if result.Kept > 20 || !strings.Contains(result.Text, "svc-0060") {
		t.Fatalf("kept %d items", result.Kept)
	}
}

func TestCompressionItemsKeepRoomForTheQuery(t *testing.T) {
	items := serviceItems(200, func(i int, item map[string]any) {
		if i%5 == 0 {
			item["status"] = "failed"
		}
		if i == 151 {
			item["summary"] = "Rebuilds the invoice ledger every night"
		}
	})
	result := requireItems(t, encodeItems(t, items), compression.Query{Message: "who rebuilds the ledger"})
	if !strings.Contains(result.Text, "svc-0151") {
		t.Fatal("errors left no room for the best match")
	}
}

func TestCompressionItemsPointToSavedLines(t *testing.T) {
	text := encodeItems(t, map[string]any{"total": 60, "items": serviceItems(60, nil), "next": "page-2"})
	result := requireItems(t, text, compression.Query{})
	if !strings.Contains(result.Text, `"next":"page-2"`) && !strings.Contains(result.Text, `"next": "page-2"`) {
		t.Fatalf("text around the array is missing: %s", result.Text)
	}
	saved := strings.Split(result.Saved, "\n")
	if len(saved) < 60 {
		t.Fatalf("single-line JSON must be saved indented, got %d lines", len(saved))
	}
	seen, markers := 0, 0
	for _, line := range strings.Split(result.Text, "\n") {
		if strings.HasPrefix(line, "{\"id\"") || strings.Contains(line, "\"id\":\"svc-") {
			seen++
		}
		parts := omittedItems.FindStringSubmatch(line)
		if parts == nil {
			continue
		}
		markers++
		count, _ := strconv.Atoi(parts[1])
		first, _ := strconv.Atoi(parts[2])
		last, _ := strconv.Atoi(parts[3])
		var omitted []map[string]any
		block := strings.TrimSuffix(strings.TrimSpace(strings.Join(saved[first-1:last], "\n")), ",")
		if err := json.Unmarshal([]byte("["+block+"]"), &omitted); err != nil {
			t.Fatalf("lines %d-%d are not whole items: %v", first, last, err)
		}
		if len(omitted) != count {
			t.Fatalf("lines %d-%d hold %d items, marker says %d", first, last, len(omitted), count)
		}
		seen += count
	}
	if markers == 0 || seen != 60 {
		t.Fatalf("markers %d, items accounted for %d", markers, seen)
	}
}

func TestCompressionItemsKeepNumbersExact(t *testing.T) {
	var parts []string
	for i := range 80 {
		parts = append(parts, fmt.Sprintf("{\"id\":90071992547409%02d,\"name\":\"entry %d\"}", i, i))
	}
	result := requireItems(t, "["+strings.Join(parts, ",")+"]", compression.Query{})
	if !strings.Contains(result.Text, parts[0]) || !strings.Contains(result.Text, parts[79]) {
		t.Fatalf("items changed: %s", result.Text)
	}
}

func TestCompressionItemsVariants(t *testing.T) {
	query := compression.Query{Message: "find the ledger"}
	var plain, uneven []string
	var fields, unevenFields []map[string]any
	for i := range 60 {
		text := fmt.Sprintf("entry %d about topic %d", i, i*7)
		if i == 30 {
			text += " ledger"
		}
		long := text
		if i == 30 {
			long += strings.Repeat(" padding", 60)
		}
		plain = append(plain, text)
		uneven = append(uneven, long)
		fields = append(fields, map[string]any{"name": fmt.Sprint("n", i), "body": text})
		unevenFields = append(unevenFields, map[string]any{"name": fmt.Sprint("n", i), "body": long})
	}
	cases := []struct {
		value any
		want  string
	}{
		{plain, compression.VariantBM25},
		{uneven, compression.VariantBM25Plus},
		{fields, compression.VariantBM25F},
		{unevenFields, compression.VariantBM25FPlus},
		{serviceItems(60, nil), compression.VariantUniform},
	}
	for _, test := range cases {
		result := requireItems(t, encodeItems(t, test.value), query)
		if result.Variant != test.want {
			t.Errorf("variant %q, want %q", result.Variant, test.want)
		}
	}
}
