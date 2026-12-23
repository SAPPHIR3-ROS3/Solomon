package pages

import "fmt"

const (
	maxFormFields  = 40
	maxFormOptions = 100
)

var formFieldTypes = []string{"choice", "multi", "text", "longtext", "number", "range", "toggle", "color", "date"}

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

type Form struct {
	Title       string      `json:"title,omitempty"`
	Description string      `json:"description,omitempty"`
	Fields      []FormField `json:"fields"`
	Submit      string      `json:"submit,omitempty"`
}

func (f Form) Page() (string, error) {
	if err := requireCount("fields", len(f.Fields), 1, maxFormFields); err != nil {
		return "", err
	}
	for i, field := range f.Fields {
		if err := field.validate(); err != nil {
			return "", fmt.Errorf("field %d: %w", i+1, err)
		}
	}
	return render("form", f.Title, f)
}

func (f FormField) validate() error {
	if err := requireText("label", f.Label); err != nil {
		return err
	}
	if err := requireOneOf("type", f.Type, formFieldTypes); err != nil {
		return err
	}
	if f.Type == "range" && f.Max <= f.Min {
		return errRange
	}
	if f.Type != "choice" && f.Type != "multi" {
		return nil
	}
	if err := requireCount("options", len(f.Options), 1, maxFormOptions); err != nil {
		return err
	}
	for i, option := range f.Options {
		if err := requireText(fmt.Sprintf("option %d label", i+1), option.Label); err != nil {
			return err
		}
	}
	return nil
}
