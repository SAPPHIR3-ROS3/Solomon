package videogen

import (
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
)

const outputVideo = "video"

var videoModelPrefixes = []string{
	"sora-", "veo-", "seedance", "kling-", "hailuo-", "hunyuanvideo", "hunyuan-video", "cogvideo",
	"mochi-1", "ltx-video", "ltx-2", "wan-", "wan2", "happyhorse-", "happywan", "grok-imagine-video",
}

var videoModelMarkers = []string{"t2v", "i2v", "ti2v"}

// IsVideoModelID recognizes video models by name when nothing declares their output.
func IsVideoModelID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	id = id[strings.LastIndex(id, "/")+1:]
	for _, prefix := range videoModelPrefixes {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ':' })
	return slices.ContainsFunc(words, func(word string) bool { return slices.Contains(videoModelMarkers, word) })
}

// OutputModalities returns what a model produces: the provider's own list
// first, then the catalog, then the model name.
func OutputModalities(p *config.Provider, id string, model modelsdev.Model, found bool) []string {
	outputs := imagegen.OutputModalities(p, id, model, found)
	if len(outputs) == 0 && IsVideoModelID(id) {
		return []string{outputVideo}
	}
	return outputs
}
