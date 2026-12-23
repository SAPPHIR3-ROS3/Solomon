package pages

import (
	"errors"
	"fmt"
)

const (
	maxMockupVariants = 12
	minMockupWidth    = 240
	maxMockupWidth    = 2560
)

type MockupVariant struct {
	Name  string `json:"name"`
	HTML  string `json:"html"`
	Notes string `json:"notes,omitempty"`
}

type Mockup struct {
	Title    string          `json:"title,omitempty"`
	Variants []MockupVariant `json:"variants"`
	CSS      string          `json:"css,omitempty"`
	Width    int             `json:"width,omitempty"`
	Choose   string          `json:"choose,omitempty"`
}

func (m Mockup) Page() (string, error) {
	if err := requireCount("variants", len(m.Variants), 1, maxMockupVariants); err != nil {
		return "", err
	}
	if m.Width != 0 && (m.Width < minMockupWidth || m.Width > maxMockupWidth) {
		return "", fmt.Errorf("width must be 0 or %d to %d px", minMockupWidth, maxMockupWidth)
	}
	names := map[string]bool{}
	for i, variant := range m.Variants {
		if err := errors.Join(requireText("name", variant.Name), requireText("html", variant.HTML)); err != nil {
			return "", fmt.Errorf("variant %d: %w", i+1, err)
		}
		if names[variant.Name] {
			return "", fmt.Errorf("variant name %q is used twice", variant.Name)
		}
		names[variant.Name] = true
	}
	return render("mockup", m.Title, m)
}
