package pages

import (
	"errors"
	"fmt"
)

const (
	maxChartSeries   = 8
	maxScatterSeries = 3
	maxChartPoints   = 2000
	maxPieSlices     = 8
)

var chartTypes = []string{"line", "area", "bar", "horizontal", "stacked", "pie", "scatter"}

type ChartSeries struct {
	Name   string      `json:"name"`
	Values []float64   `json:"values,omitempty"`
	Points [][]float64 `json:"points,omitempty"`
}

type Chart struct {
	Type        string        `json:"type"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	Labels      []string      `json:"labels,omitempty"`
	Series      []ChartSeries `json:"series"`
	Unit        string        `json:"unit,omitempty"`
	XLabel      string        `json:"xLabel,omitempty"`
	YLabel      string        `json:"yLabel,omitempty"`
}

func (c Chart) Page() (string, error) {
	if err := c.validate(); err != nil {
		return "", err
	}
	return render("chart", c.Title, c)
}

func (c Chart) validate() error {
	if err := requireOneOf("type", c.Type, chartTypes); err != nil {
		return err
	}
	if c.Type == "scatter" {
		return c.validateScatter()
	}
	limit, labels := maxChartSeries, maxChartPoints
	if c.Type == "pie" {
		limit, labels = 1, maxPieSlices
	}
	if err := requireCount("series", len(c.Series), 1, limit); err != nil {
		return err
	}
	if err := requireCount("labels", len(c.Labels), 1, labels); err != nil {
		return err
	}
	for i, series := range c.Series {
		if len(series.Points) > 0 {
			return fmt.Errorf("series %d: points are only for scatter charts, use values", i+1)
		}
		if len(series.Values) != len(c.Labels) {
			return fmt.Errorf("series %d has %d values for %d labels", i+1, len(series.Values), len(c.Labels))
		}
		if err := c.validateSeries(i); err != nil {
			return err
		}
	}
	return nil
}

func (c Chart) validateSeries(index int) error {
	series := c.Series[index]
	if len(c.Series) > 1 {
		if err := requireText(fmt.Sprintf("series %d name", index+1), series.Name); err != nil {
			return err
		}
	}
	if c.Type != "pie" && c.Type != "stacked" {
		return nil
	}
	total := 0.0
	for _, value := range series.Values {
		if value < 0 {
			return fmt.Errorf("%s charts cannot show negative values", c.Type)
		}
		total += value
	}
	if c.Type == "pie" && total == 0 {
		return errors.New("pie values add up to zero")
	}
	return nil
}

func (c Chart) validateScatter() error {
	if err := requireCount("series", len(c.Series), 1, maxScatterSeries); err != nil {
		return err
	}
	for i, series := range c.Series {
		if err := c.validateSeries(i); err != nil {
			return err
		}
		if err := requireCount(fmt.Sprintf("series %d points", i+1), len(series.Points), 1, maxChartPoints); err != nil {
			return err
		}
		for j, point := range series.Points {
			if len(point) != 2 {
				return fmt.Errorf("series %d point %d must be [x, y]", i+1, j+1)
			}
		}
	}
	return nil
}
