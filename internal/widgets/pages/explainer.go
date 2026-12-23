package pages

import "fmt"

const maxExplainerSteps = 40

type ExplainerStep struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	HTML  string `json:"html,omitempty"`
	Code  string `json:"code,omitempty"`
}

type Explainer struct {
	Title string          `json:"title,omitempty"`
	CSS   string          `json:"css,omitempty"`
	Steps []ExplainerStep `json:"steps"`
}

func (e Explainer) Page() (string, error) {
	if err := requireCount("steps", len(e.Steps), 2, maxExplainerSteps); err != nil {
		return "", err
	}
	for i, step := range e.Steps {
		if err := requireText("title", step.Title); err != nil {
			return "", fmt.Errorf("step %d: %w", i+1, err)
		}
		if err := requireText("text, html or code", step.Text+step.HTML+step.Code); err != nil {
			return "", fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	return render("explainer", e.Title, e)
}
