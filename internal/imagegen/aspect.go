package imagegen

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// AspectRatios lists the aspect ratios accepted by image generation.
var AspectRatios = []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9", "9:21", "2:1", "1:2", "5:4", "4:5"}

var openRouterAspectRatios = []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"}

var cursorAspectRatios = []string{"1:1", "4:3", "3:4", "16:9", "9:16"}

var (
	gptImagePresets = []string{"1024x1024", "1536x1024", "1024x1536"}
	dallE3Presets   = []string{"1024x1024", "1792x1024", "1024x1792"}
	dallE2Presets   = []string{"1024x1024"}
)

var customSizeModel = regexp.MustCompile(`^gpt-image-(\d+)`)

const (
	squareTieThreshold = 1.5
	tieTolerance       = 1e-9
	customSizeLongEdge = 1536
	customSizeStep     = 16
)

// Aspect is a validated width:height ratio; the zero value lets the provider decide.
type Aspect struct {
	W, H int
}

// ParseAspect validates an aspect ratio against AspectRatios. Empty and "auto" mean no preference.
func ParseAspect(raw string) (Aspect, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "auto") {
		return Aspect{}, nil
	}
	for _, allowed := range AspectRatios {
		if raw == allowed {
			return parseRatio(raw)
		}
	}
	return Aspect{}, fmt.Errorf("unsupported aspect ratio %q; use one of %s", raw, strings.Join(AspectRatios, ", "))
}

func parseRatio(raw string) (Aspect, error) {
	w, h, ok := strings.Cut(raw, ":")
	if !ok {
		w, h, ok = strings.Cut(raw, "x")
	}
	width, errW := strconv.Atoi(strings.TrimSpace(w))
	height, errH := strconv.Atoi(strings.TrimSpace(h))
	if !ok || errW != nil || errH != nil || width <= 0 || height <= 0 {
		return Aspect{}, fmt.Errorf("invalid ratio %q", raw)
	}
	return Aspect{W: width, H: height}, nil
}

// IsZero reports whether no aspect ratio was requested.
func (a Aspect) IsZero() bool { return a.W == 0 || a.H == 0 }

func (a Aspect) String() string {
	if a.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d:%d", a.W, a.H)
}

func (a Aspect) ratio() float64 { return float64(a.W) / float64(a.H) }

// Nearest returns the option, written as W:H or WxH, whose ratio is closest to a.
// Ties go to the squarest option when a is under 1.5:1, otherwise to the most elongated one.
func (a Aspect) Nearest(options []string) string {
	tied := a.closest(options)
	if len(tied) == 0 {
		return ""
	}
	towardSquare := a.elongation() < squareTieThreshold
	best := tied[0]
	for _, option := range tied[1:] {
		if a.preferTied(option, best, towardSquare) {
			best = option
		}
	}
	return best
}

// CursorRatio is the closest ratio accepted by Cursor's image tool, or empty without a preference.
func (a Aspect) CursorRatio() string {
	if a.IsZero() {
		return ""
	}
	return a.Nearest(cursorAspectRatios)
}

func (a Aspect) preferTied(option, current string, towardSquare bool) bool {
	candidate, _ := parseRatio(option)
	incumbent, _ := parseRatio(current)
	if diff := candidate.elongation() - incumbent.elongation(); math.Abs(diff) > tieTolerance {
		return (diff < 0) == towardSquare
	}
	return candidate.orientation() == a.orientation() && incumbent.orientation() != a.orientation()
}

func (a Aspect) elongation() float64 {
	return math.Max(a.ratio(), 1/a.ratio())
}

func (a Aspect) orientation() int {
	switch {
	case a.W > a.H:
		return 1
	case a.W < a.H:
		return -1
	}
	return 0
}

func (a Aspect) closest(options []string) []string {
	var tied []string
	bestDistance := math.Inf(1)
	for _, option := range options {
		candidate, err := parseRatio(option)
		if err != nil {
			continue
		}
		distance := math.Abs(math.Log(candidate.ratio() / a.ratio()))
		switch {
		case distance < bestDistance-tieTolerance:
			tied, bestDistance = []string{option}, distance
		case distance <= bestDistance+tieTolerance:
			tied = append(tied, option)
		}
	}
	return tied
}

// openAISize converts a to a pixel size accepted by an OpenAI image model.
func (a Aspect) openAISize(model string) string {
	if a.IsZero() || !isOpenAIImageModel(model) {
		return ""
	}
	id := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	switch {
	case strings.HasPrefix(id, "dall-e-2"):
		return a.Nearest(dallE2Presets)
	case strings.HasPrefix(id, "dall-e"):
		return a.Nearest(dallE3Presets)
	}
	if match := customSizeModel.FindStringSubmatch(id); match != nil {
		if major, _ := strconv.Atoi(match[1]); major >= 2 {
			return a.customSize()
		}
	}
	return a.Nearest(gptImagePresets)
}

func (a Aspect) customSize() string {
	if a.W == a.H {
		return "1024x1024"
	}
	long, short := a.W, a.H
	if short > long {
		long, short = short, long
	}
	shortEdge := int(math.Round(float64(customSizeLongEdge)*float64(short)/float64(long)/customSizeStep)) * customSizeStep
	if a.W > a.H {
		return fmt.Sprintf("%dx%d", customSizeLongEdge, shortEdge)
	}
	return fmt.Sprintf("%dx%d", shortEdge, customSizeLongEdge)
}

// promptSuffix states the aspect ratio for providers that only honor it in the prompt.
func (a Aspect) promptSuffix() string {
	if a.IsZero() {
		return ""
	}
	orientation := "square"
	switch {
	case a.W > a.H:
		orientation = "landscape, wider than tall"
	case a.H > a.W:
		orientation = "portrait, taller than wide"
	}
	return fmt.Sprintf("\n\nAspect ratio: %s (%s).", a, orientation)
}

func isOpenAIImageModel(model string) bool {
	id := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	for _, prefix := range imageModelPrefixes {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}
