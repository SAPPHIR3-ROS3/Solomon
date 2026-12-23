package sdk

import "encoding/json"

type ChartSeries struct {
	Name   string      `json:"name"`
	Values []float64   `json:"values,omitempty"`
	Points [][]float64 `json:"points,omitempty"`
}

type ChartRequest struct {
	Type        string        `json:"type"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	Labels      []string      `json:"labels,omitempty"`
	Series      []ChartSeries `json:"series"`
	Unit        string        `json:"unit,omitempty"`
	XLabel      string        `json:"xLabel,omitempty"`
	YLabel      string        `json:"yLabel,omitempty"`
}

type FormOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type FormField struct {
	Label       string       `json:"label"`
	Type        string       `json:"type"`
	Help        string       `json:"help,omitempty"`
	Options     []FormOption `json:"options,omitempty"`
	Default     string       `json:"default,omitempty"`
	Placeholder string       `json:"placeholder,omitempty"`
	Required    bool         `json:"required,omitempty"`
	Min         float64      `json:"min,omitempty"`
	Max         float64      `json:"max,omitempty"`
	Step        float64      `json:"step,omitempty"`
}

type FormRequest struct {
	Title       string      `json:"title,omitempty"`
	Description string      `json:"description,omitempty"`
	Fields      []FormField `json:"fields"`
	Submit      string      `json:"submit,omitempty"`
}

type MockupVariant struct {
	Name  string `json:"name"`
	HTML  string `json:"html"`
	Notes string `json:"notes,omitempty"`
}

type MockupRequest struct {
	Title    string          `json:"title,omitempty"`
	Variants []MockupVariant `json:"variants"`
	CSS      string          `json:"css,omitempty"`
	Width    int             `json:"width,omitempty"`
	Choose   string          `json:"choose,omitempty"`
}

type CalculatorOption struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type CalculatorInput struct {
	Name    string             `json:"name"`
	Label   string             `json:"label"`
	Type    string             `json:"type"`
	Options []CalculatorOption `json:"options,omitempty"`
	Min     float64            `json:"min"`
	Max     float64            `json:"max"`
	Step    float64            `json:"step,omitempty"`
	Default float64            `json:"default"`
	Unit    string             `json:"unit,omitempty"`
}

type CalculatorOutput struct {
	Name     string `json:"name,omitempty"`
	Label    string `json:"label"`
	Formula  string `json:"formula"`
	Unit     string `json:"unit,omitempty"`
	Decimals int    `json:"decimals,omitempty"`
}

type CalculatorRequest struct {
	Title       string             `json:"title,omitempty"`
	Description string             `json:"description,omitempty"`
	Inputs      []CalculatorInput  `json:"inputs"`
	Outputs     []CalculatorOutput `json:"outputs"`
	Submit      string             `json:"submit,omitempty"`
}

type ExplainerStep struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	HTML  string `json:"html,omitempty"`
	Code  string `json:"code,omitempty"`
}

type ExplainerRequest struct {
	Title string          `json:"title,omitempty"`
	CSS   string          `json:"css,omitempty"`
	Steps []ExplainerStep `json:"steps"`
}

type ComparisonSide struct {
	Label string `json:"label,omitempty"`
	Image string `json:"image,omitempty"`
	HTML  string `json:"html,omitempty"`
}

type ComparisonRequest struct {
	Title  string         `json:"title,omitempty"`
	CSS    string         `json:"css,omitempty"`
	Before ComparisonSide `json:"before"`
	After  ComparisonSide `json:"after"`
}

type withIntent[T any] struct {
	Request T
	Intent  string
}

func (r withIntent[T]) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(r.Request)
	if err != nil {
		return nil, err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields["intent"], err = json.Marshal(r.Intent); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func createVisual[T any](name string, req T, intent string) (Widget, error) {
	var result Widget
	raw, err := callTool(name, withIntent[T]{Request: req, Intent: intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
		result.Valid = err == nil
	}
	return result, err
}

func CreateChart(req ChartRequest, intent string) (Widget, error) {
	return createVisual("createChart", req, intent)
}

func CreateForm(req FormRequest, intent string) (Widget, error) {
	return createVisual("createForm", req, intent)
}

func CreateMockup(req MockupRequest, intent string) (Widget, error) {
	return createVisual("createMockup", req, intent)
}

func CreateCalculator(req CalculatorRequest, intent string) (Widget, error) {
	return createVisual("createCalculator", req, intent)
}

func CreateExplainer(req ExplainerRequest, intent string) (Widget, error) {
	return createVisual("createExplainer", req, intent)
}

func CreateComparison(req ComparisonRequest, intent string) (Widget, error) {
	return createVisual("createComparison", req, intent)
}
