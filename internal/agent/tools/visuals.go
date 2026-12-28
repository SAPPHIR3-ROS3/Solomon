package tools

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets/pages"
)

const visualEmbedNote = " The intent of the call is saved with the widget and shown to the user, so say what the widget is for. Returns a Widget; print Embed and write that block on its own lines in your reply, otherwise the user sees nothing. It renders in the web and desktop apps, not in the terminal."

type visualTool struct {
	name        string
	description string
	sdkCall     string
	searchTerms string
	build       func(env *Env, raw json.RawMessage) (title, html string, err error)
}

var visualTools = []visualTool{
	{
		name: "createChart",
		description: "Show data as an interactive chart inside your reply: hover values, a legend that hides series, keyboard navigation and a data table. Use it whenever numbers have a trend, a distribution, a composition or a ranking worth seeing: benchmarks, metrics over time, usage, costs, survey results. Use Mermaid instead for diagrams of structure or flow, and plain text for two or three numbers. " +
			"Type: line (change over ordered labels), area (the same, for volume), bar (compare categories), horizontal (bars for long or many names, sort them yourself), stacked (parts of totals), pie (shares of one whole, at most 8), scatter (relation of two measures). " +
			"Give Labels and, for each of up to 8 Series, Values of the same length. A pie takes one series; scatter takes up to 3 series with Points as [x, y] pairs and no Labels. Series with different units need separate charts." + visualEmbedNote,
		sdkCall:     "CreateChart(req ChartRequest, intent string) (Widget, error); ChartRequest{Type, Title, Description string; Labels []string; Series []ChartSeries; Unit, XLabel, YLabel string}; ChartSeries{Name string; Values []float64; Points [][]float64}",
		searchTerms: "chart graph plot data visualize visualization line area bar column histogram pie donut scatter trend statistics metrics benchmark dashboard numbers percentages widget",
		build:       buildVisual[pages.Chart],
	},
	{
		name: "createForm",
		description: "Ask the user for a decision or for several details at once with a form inside your reply. Use it when the answer is one of a few options, or when you need three or more parameters before continuing; ask a single open question in plain text. " +
			"A form with one choice field and no Submit shows its options as buttons that answer with one click. Otherwise the user fills the fields and presses Submit. The answers go to the message box as \"Label: value\" lines, the user reviews and sends them, and you receive them as the next message, so end your turn after showing the form. " +
			"Field Type: choice (one of Options), multi (any of Options, Default is comma-separated), text, longtext, number, range (needs Min and Max), toggle, color, date (Default as YYYY-MM-DD). Put trade-offs in each option's Description. Never ask for passwords, tokens or keys: the answers become part of the conversation." + visualEmbedNote,
		sdkCall:     "CreateForm(req FormRequest, intent string) (Widget, error); FormRequest{Title, Description string; Fields []FormField; Submit string}; FormField{Label, Type, Help string; Options []FormOption; Default, Placeholder string; Required bool; Min, Max, Step float64}; FormOption{Label, Description string}",
		searchTerms: "form ask question questions choose choice choices option options select pick decide decision input survey questionnaire preferences parameters buttons confirm user answer widget",
		build:       buildVisual[pages.Form],
	},
	{
		name: "createMockup",
		description: "Show how an interface could look before building it: one or more HTML variants of a screen, component, layout or style, in tabs or side by side, each with a button to pick it. Use it for UI proposals, redesigns, palettes, typography and landing pages; prefer 2 or 3 clearly different variants when the direction is still open. The pick goes to the message box as \"Title: Variant\". " +
			"Each variant's HTML is a page or fragment that runs isolated from the others and without network: inline JavaScript works, images must be data URIs, links do nothing. CSS is shared by all variants. It starts from the app's dark theme and its --color-* variables (canvas, surface, surface-raised, border, text, text-muted, accent, accent-contrast, danger, success); a design with its own look must set its own background and colors. Width is the simulated viewport in px, for example 390 for a phone or 1280 for a desktop; omit it to follow the chat width. Choose is the label of the pick button; a single variant has the button only when Choose is set. Notes explains a variant below it." + visualEmbedNote,
		sdkCall:     "CreateMockup(req MockupRequest, intent string) (Widget, error); MockupRequest{Title string; Variants []MockupVariant; CSS string; Width int; Choose string}; MockupVariant{Name, HTML, Notes string}",
		searchTerms: "mockup mock wireframe prototype ui ux interface design screen page layout component style theme palette colors typography font variant variants alternatives proposal html css preview widget",
		build:       buildVisual[pages.Mockup],
	},
	{
		name: "createCalculator",
		description: "Let the user explore a \"what if\" with sliders and fields that recompute results live: cost or capacity estimates, loans, sizing, conversions, timing and scoring trade-offs. Use it when the answer depends on values the user may want to change; when all values are fixed, just state the result. " +
			"Input Type: range (needs Min and Max), number, or choice (Options with a Label and a numeric Value); Name is the variable used in formulas, Default its starting value. Outputs are computed in order: Formula is an arithmetic expression with + - * / % ** ( ), comparisons, && || ! and a ? b : c, the input names, the Name of earlier outputs, PI, E, and abs ceil floor round trunc sign sqrt cbrt pow exp log log2 log10 min max hypot sin cos tan asin acos atan atan2 sinh cosh tanh. Decimals defaults to 2 at most. Set Submit to add a button that puts the chosen values and results in the message box." + visualEmbedNote,
		sdkCall:     "CreateCalculator(req CalculatorRequest, intent string) (Widget, error); CalculatorRequest{Title, Description string; Inputs []CalculatorInput; Outputs []CalculatorOutput; Submit string}; CalculatorInput{Name, Label, Type string; Options []CalculatorOption; Min, Max, Step, Default float64; Unit string}; CalculatorOption{Label string; Value float64}; CalculatorOutput{Name, Label, Formula, Unit string; Decimals int}",
		searchTerms: "calculator calculate estimate estimator slider sliders what-if scenario simulate simulation formula compute cost price loan budget capacity sizing convert conversion parameters interactive widget",
		build:       buildVisual[pages.Calculator],
	},
	{
		name: "createExplainer",
		description: "Explain something that happens in stages as steps the user moves through at their own pace: how an algorithm transforms its data, a request's path through a system, a state machine, a bug's sequence of events, a timeline or a procedure. Use it when each step changes what the reader should picture; use a plain list when the text alone is clear, and Mermaid for a single static diagram. " +
			"Each step has a Title and at least one of Text (plain text), HTML (a visual, usually an inline SVG that redraws the same scene with the change highlighted) and Code. HTML is static: scripts do not run. CSS is shared by the HTML of all steps; use currentColor and the --color-* variables (accent, text, text-muted, surface-raised, border, danger, success) to match the theme. Keep the visual the same size in every step." + visualEmbedNote,
		sdkCall:     "CreateExplainer(req ExplainerRequest, intent string) (Widget, error); ExplainerRequest{Title, CSS string; Steps []ExplainerStep}; ExplainerStep{Title, Text, HTML, Code string}",
		searchTerms: "explain explainer explanation step steps stepper walkthrough tutorial algorithm animation visualize illustrate teach how works sequence stages timeline process flow trace svg widget",
		build:       buildVisual[pages.Explainer],
	},
	{
		name: "createComparison",
		description: "Compare two versions of the same thing with a draggable divider: before and after an edit, a restyle, a crop, a render or a compression setting, or a design against its implementation. Use it when the difference is visual and both versions are aligned; use createMockup for unrelated alternatives and a diff for text or code. " +
			"Give both sides an Image (a PNG, JPEG, GIF or WebP file path, including chat:// paths) or both sides HTML (a static page or fragment, with CSS shared by both). Both should have the same size or aspect ratio. Labels default to Before and After. The two images can take about 5 MiB together." + visualEmbedNote,
		sdkCall:     "CreateComparison(req ComparisonRequest, intent string) (Widget, error); ComparisonRequest{Title, CSS string; Before, After ComparisonSide}; ComparisonSide{Label, Image, HTML string}",
		searchTerms: "compare comparison before after difference slider divider versus vs image images screenshot screenshots visual regression old new version widget",
		build:       buildComparison,
	},
}

func visualToolByName(name string) (visualTool, bool) {
	for _, tool := range visualTools {
		if tool.name == name {
			return tool, true
		}
	}
	return visualTool{}, false
}

func visualDeferredTools() []deferredTool {
	catalog := make([]deferredTool, 0, len(visualTools))
	for _, tool := range visualTools {
		catalog = append(catalog, deferredTool{Name: tool.name, Description: tool.description, SDKCall: tool.sdkCall, Mode: "deferred", SearchTerms: tool.searchTerms})
	}
	return catalog
}

func execVisual(env *Env, tool visualTool, raw json.RawMessage) (any, error) {
	projectHex, chatID, err := widgetChat(env)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tool.name, err)
	}
	title, html, err := tool.build(env, raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tool.name, err)
	}
	intent, _ := tooling.ToolIntent(raw)
	widget, err := widgets.CreatePage(projectHex, chatID, widgets.Details{Title: title, Intent: intent}, html, time.Now())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tool.name, err)
	}
	return createdWidget(env, widget), nil
}

type visualPage interface {
	Page() (string, error)
}

func buildVisual[T visualPage](_ *Env, raw json.RawMessage) (string, string, error) {
	var spec T
	if err := json.Unmarshal(raw, &spec); err != nil {
		return "", "", err
	}
	var header struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return "", "", err
	}
	html, err := spec.Page()
	return header.Title, html, err
}

func buildComparison(env *Env, raw json.RawMessage) (string, string, error) {
	var spec pages.Comparison
	if err := json.Unmarshal(raw, &spec); err != nil {
		return "", "", err
	}
	for _, side := range []*pages.ComparisonSide{&spec.Before, &spec.After} {
		if side.Image = strings.TrimSpace(side.Image); side.Image == "" {
			continue
		}
		var err error
		if side.Image, err = imageDataURI(env, side.Image); err != nil {
			return "", "", err
		}
	}
	html, err := spec.Page()
	return spec.Title, html, err
}

func imageDataURI(env *Env, source string) (string, error) {
	path, err := jailedPath(env, source)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > widgets.MaxPageBytes {
		return "", fmt.Errorf("%s must be an image file smaller than %d MiB", source, widgets.MaxPageBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	switch mime := http.DetectContentType(data); mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	default:
		return "", fmt.Errorf("%s is %s: use PNG, JPEG, GIF or WebP", source, mime)
	}
}
