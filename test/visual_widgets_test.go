package test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

var visualToolCases = map[string]map[string]any{
	"createChart": {
		"type": "line", "title": "Latency", "description": "p95 per release", "unit": "ms", "xLabel": "Release",
		"labels": []string{"v1", "v2", "v3", "v4", "v5", "v6"},
		"series": []map[string]any{{"name": "API", "values": []float64{120, 132, 101, 94, 90, 71}}, {"name": "Search", "values": []float64{220, 182, 191, 134, 150, 130}}},
	},
	"createForm": {
		"title": "Setup", "fields": []map[string]any{
			{"label": "Database", "type": "choice", "required": true, "options": []map[string]any{{"label": "SQLite", "description": "One file, no server"}, {"label": "PostgreSQL", "description": "Concurrent writes"}}},
			{"label": "Workers", "type": "range", "min": 1, "max": 16, "step": 1, "default": "4"},
			{"label": "Notes </script><b>x</b>", "type": "longtext"},
		},
	},
	"createMockup": {
		"title": "Login", "css": "button{padding:10px}", "variants": []map[string]any{
			{"name": "Card", "html": "<div style='padding:40px;height:200px'><button>Sign in</button></div>", "notes": "Centered"},
			{"name": "Split", "html": "<div style='padding:20px;height:300px'><button>Enter</button></div>"},
		},
	},
	"createCalculator": {
		"title": "Cost", "submit": "Use", "inputs": []map[string]any{
			{"name": "users", "label": "Users", "type": "range", "min": 0, "max": 1000, "step": 10, "default": 100},
			{"name": "plan", "label": "Plan", "type": "choice", "options": []map[string]any{{"label": "Basic", "value": 2}, {"label": "Pro", "value": 5}}, "default": 5},
		},
		"outputs": []map[string]any{{"name": "monthly", "label": "Monthly", "formula": "users * plan", "unit": "€"}, {"label": "Yearly", "formula": "monthly > 100 ? round(monthly * 12 * 0.9) : monthly * 12", "unit": "€"}},
	},
	"createExplainer": {
		"title": "Swap", "steps": []map[string]any{
			{"title": "Start", "text": "Two values", "html": "<svg viewBox='0 0 200 60'><rect width='90' height='50' fill='var(--color-accent)'/></svg>"},
			{"title": "End", "code": "a, b = b, a"},
		},
	},
	"createComparison": {
		"title": "Icon", "before": map[string]any{"image": "before.png"}, "after": map[string]any{"image": "after.png", "label": "New"},
	},
}

func visualTestEnv(t *testing.T) *tools.Env {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	writeWidgetTestImage(t, env.ProjRoot, "before.png")
	writeWidgetTestImage(t, env.ProjRoot, "after.png")
	return env
}

func visualArgs(base map[string]any, changes map[string]any) map[string]any {
	args := map[string]any{"intent": "show"}
	for _, source := range []map[string]any{base, changes} {
		for key, value := range source {
			args[key] = value
		}
	}
	return args
}

func TestVisualToolsCreateHTMLWidgets(t *testing.T) {
	env := visualTestEnv(t)
	for name, base := range visualToolCases {
		result, err := runImageTool(t, env, name, visualArgs(base, nil))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if result["type"] != widgets.TypeHTML || result["title"] != base["title"] || !strings.HasPrefix(result["embed"].(string), "```widget\n") {
			t.Fatalf("%s: unexpected result %v", name, result)
		}
		widget, err := widgets.Get(widgetTestProject, "chat-1", result["id"].(string))
		if err != nil {
			t.Fatal(err)
		}
		page, err := widgets.ReadItem(widgetTestProject, "chat-1", widget.Items[0])
		if err != nil {
			t.Fatal(err)
		}
		_, rest, found := strings.Cut(string(page), `<script type="application/json" id="data">`)
		payload, _, closed := strings.Cut(rest, "</script>")
		var spec map[string]any
		if !found || !closed || json.Unmarshal([]byte(payload), &spec) != nil || spec["title"] != base["title"] {
			t.Fatalf("%s: page data is not intact: %.300s", name, payload)
		}
		if folder := os.Getenv("SOLOMON_TEST_VISUALS_DIR"); folder != "" {
			_, data := widgets.ExportItem(widget, widget.Items[0], page)
			if err := os.WriteFile(filepath.Join(folder, name+".html"), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestVisualToolsRejectInvalidRequests(t *testing.T) {
	env := visualTestEnv(t)
	formula := func(text string) map[string]any {
		return map[string]any{"outputs": []map[string]any{{"label": "Out", "formula": text}}}
	}
	for _, test := range []struct {
		tool    string
		changes map[string]any
		want    string
	}{
		{"createChart", map[string]any{"type": "radar"}, "not supported"},
		{"createChart", map[string]any{"labels": []string{"v1"}}, "6 values for 1 labels"},
		{"createChart", map[string]any{"type": "pie"}, "series needs 1 to 1"},
		{"createChart", map[string]any{"type": "stacked", "labels": []string{"a"}, "series": []map[string]any{{"values": []float64{-1}}}}, "negative"},
		{"createChart", map[string]any{"type": "scatter", "series": []map[string]any{{"points": [][]float64{{1}}}}}, "must be [x, y]"},
		{"createForm", map[string]any{"fields": []map[string]any{{"label": "A", "type": "choice"}}}, "options needs"},
		{"createForm", map[string]any{"fields": []map[string]any{{"label": "A", "type": "range"}}}, "max must be greater"},
		{"createMockup", map[string]any{"variants": []map[string]any{{"name": "A", "html": "a"}, {"name": "A", "html": "b"}}}, "used twice"},
		{"createMockup", map[string]any{"width": 10}, "width must be"},
		{"createCalculator", formula("users * price"), "\"price\""},
		{"createCalculator", formula("fetch('x')"), "\"fetch\""},
		{"createCalculator", formula("users; alert"), "unexpected \";\""},
		{"createCalculator", formula("(users"), "unbalanced"},
		{"createCalculator", formula("users(1)"), "wrong way"},
		{"createExplainer", map[string]any{"steps": []map[string]any{{"title": "A", "text": "x"}}}, "steps needs 2"},
		{"createComparison", map[string]any{"after": map[string]any{"html": "<b>x</b>"}}, "both sides"},
		{"createComparison", map[string]any{"after": map[string]any{"image": "../after.png"}}, ""},
	} {
		if _, err := runImageTool(t, env, test.tool, visualArgs(visualToolCases[test.tool], test.changes)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s %v: expected %q, got %v", test.tool, test.changes, test.want, err)
		}
	}
}

func TestSearchToolsFindsVisualTools(t *testing.T) {
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir()}
	for query, want := range map[string]string{
		"bar chart": "createChart", "ask user to choose": "createForm", "ui mockup variants": "createMockup",
		"cost estimator sliders": "createCalculator", "step by step algorithm": "createExplainer", "before after screenshots": "createComparison",
	} {
		result, err := runImageTool(t, env, "searchTools", map[string]any{"query": query, "intent": "find"})
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(result)
		if err != nil || !strings.Contains(string(encoded), `"name":"`+want+`"`) {
			t.Fatalf("%q did not find %s", query, want)
		}
	}
}

func TestVisualToolsRunFromOrchestrate(t *testing.T) {
	source := `package main
import (
 "fmt"
 "sdk"
)
func show(widget sdk.Widget, err error) {
 if err != nil { panic(err) }
 if !widget.Valid || widget.Type != "html" { panic("unexpected widget") }
 fmt.Println(widget.Embed)
}
func main() {
 show(sdk.CreateChart(sdk.ChartRequest{Type: "bar", Title: "Sizes", Labels: []string{"a", "b"}, Series: []sdk.ChartSeries{{Values: []float64{0, 2}}}}, "show sizes"))
 show(sdk.CreateForm(sdk.FormRequest{Fields: []sdk.FormField{{Label: "Pick", Type: "choice", Options: []sdk.FormOption{{Label: "A"}, {Label: "B"}}}}}, "ask"))
 show(sdk.CreateMockup(sdk.MockupRequest{Variants: []sdk.MockupVariant{{Name: "A", HTML: "<b>a</b>"}}}, "show mockup"))
 show(sdk.CreateCalculator(sdk.CalculatorRequest{Inputs: []sdk.CalculatorInput{{Name: "n", Label: "N", Type: "range", Max: 9}}, Outputs: []sdk.CalculatorOutput{{Label: "Double", Formula: "n * 2"}}}, "estimate"))
 show(sdk.CreateExplainer(sdk.ExplainerRequest{Steps: []sdk.ExplainerStep{{Title: "One", Text: "a"}, {Title: "Two", Code: "b"}}}, "explain"))
 show(sdk.CreateComparison(sdk.ComparisonRequest{Before: sdk.ComparisonSide{HTML: "<b>a</b>"}, After: sdk.ComparisonSide{HTML: "<b>b</b>"}}, "compare"))
}`
	args, err := json.Marshal(map[string]string{"source": source, "intent": "show visuals"})
	if err != nil {
		t.Fatal(err)
	}
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{{ID: "visuals", Name: "orchestrate", Arguments: string(args)}}},
		{Content: "done"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		r.ProjHex = widgetTestProject
		r.Session.ID = "chat-1"
	})
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, message := range rt.Session.Messages {
		if message.Role == "tool" && message.ToolCallID == "visuals" {
			var result struct {
				Output string `json:"output"`
			}
			if err := json.Unmarshal([]byte(message.Content), &result); err != nil || strings.Count(result.Output, "```widget") != 6 {
				t.Fatalf("unexpected result: %v %s", err, message.Content)
			}
			return
		}
	}
	t.Fatal("missing orchestrate result")
}
