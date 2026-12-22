package videogen

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

// Spec is what a provider declares about a video model.
type Spec struct {
	ID           string            `json:"id"`
	AspectRatios []string          `json:"supported_aspect_ratios"`
	Resolutions  []string          `json:"supported_resolutions"`
	Seconds      []int             `json:"supported_durations"`
	Frames       []string          `json:"supported_frame_images"`
	Audio        bool              `json:"generate_audio"`
	Pricing      map[string]string `json:"pricing_skus"`
	Requires     []string          `json:"required_input_modalities"`
}

// Usable reports whether text and images are enough to run the model.
func (s Spec) Usable() bool {
	return !slices.Contains(s.Requires, "video") && !slices.Contains(s.Requires, "audio")
}

// Durations writes the accepted lengths compactly, such as "4, 6, 8" or "3-15".
func (s Spec) Durations() string {
	values := slices.Clone(s.Seconds)
	values = slices.DeleteFunc(values, func(value int) bool { return value <= 0 })
	slices.Sort(values)
	var parts []string
	for i := 0; i < len(values); {
		j := i
		for j+1 < len(values) && values[j+1] == values[j]+1 {
			j++
		}
		switch {
		case j-i >= 2:
			parts = append(parts, fmt.Sprintf("%d-%d", values[i], values[j]))
			i = j + 1
		default:
			parts = append(parts, strconv.Itoa(values[i]))
			i++
		}
	}
	return strings.Join(parts, ", ")
}

// Specs lists the video models of OpenRouter with their limits and prices.
func Specs(ctx context.Context, baseURL string) (map[string]Spec, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/videos/models", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list video models: %s", resp.Status)
	}
	return ParseSpecs(json.NewDecoder(resp.Body))
}

// ParseSpecs reads a video model list.
func ParseSpecs(decoder *json.Decoder) (map[string]Spec, error) {
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := decoder.Decode(&list); err != nil {
		return nil, fmt.Errorf("decode video models: %w", err)
	}
	specs := make(map[string]Spec, len(list.Data))
	for _, raw := range list.Data {
		var spec Spec
		if json.Unmarshal(raw, &spec) == nil && spec.ID != "" {
			specs[spec.ID] = spec
		}
	}
	return specs, nil
}
