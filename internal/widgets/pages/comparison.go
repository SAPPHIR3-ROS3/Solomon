package pages

import (
	"errors"
	"strings"
)

type ComparisonSide struct {
	Label string `json:"label"`
	Image string `json:"image,omitempty"`
	HTML  string `json:"html,omitempty"`
}

type Comparison struct {
	Title  string         `json:"title,omitempty"`
	CSS    string         `json:"css,omitempty"`
	Before ComparisonSide `json:"before"`
	After  ComparisonSide `json:"after"`
}

func (c Comparison) Page() (string, error) {
	if strings.TrimSpace(c.Before.Label) == "" {
		c.Before.Label = "Before"
	}
	if strings.TrimSpace(c.After.Label) == "" {
		c.After.Label = "After"
	}
	images := c.Before.Image != "" && c.After.Image != ""
	markup := strings.TrimSpace(c.Before.HTML) != "" && strings.TrimSpace(c.After.HTML) != ""
	mixed := (c.Before.Image != "" || c.After.Image != "") && (c.Before.HTML != "" || c.After.HTML != "")
	if mixed || images == markup {
		return "", errors.New("give both sides an image, or both sides html")
	}
	return render("comparison", c.Title, c)
}
