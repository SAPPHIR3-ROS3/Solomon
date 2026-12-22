// Package imagegen generates images with image-output models and saves them as files.
package imagegen

import (
	"context"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsapi"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
)

// AutoModel lets the provider pick the image model. The ChatGPT subscription
// routes always choose it server-side and report it in the response.
const AutoModel = "auto"

// CursorModel stands for the image tool of the Cursor subscription, which
// chooses the model and names it only in the provenance of the image.
const CursorModel = "cursor-image"

var imageModelPrefixes = []string{"gpt-image", "dall-e", "chatgpt-image"}

// IsImageModelID recognizes image models by name when no catalog entry exists.
func IsImageModelID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	for _, prefix := range imageModelPrefixes {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return strings.Contains(id, "-image")
}

// OutputModalities returns the output modalities declared by the provider or,
// failing that, by the catalog, adding the image
// output for models recognized by name.
func OutputModalities(p *config.Provider, id string, model modelsdev.Model, found bool) []string {
	var outputs []string
	if p != nil {
		outputs = modelsapi.Outputs(p.BaseURL, id)
	}
	if len(outputs) == 0 && found {
		outputs = model.Modalities.Output
	}
	if (IsImageModelID(id) || isProviderAutoModel(p, id)) && !containsFold(outputs, "image") {
		outputs = append(append([]string(nil), outputs...), "image")
	}
	return outputs
}

// IsImageModel reports whether the provider model produces images.
func IsImageModel(ctx context.Context, p *config.Provider, id string) bool {
	if p == nil || strings.TrimSpace(id) == "" {
		return false
	}
	if IsImageModelID(id) || isProviderAutoModel(p, id) {
		return true
	}
	catalog, err := modelsdev.Load(ctx)
	if err != nil {
		return false
	}
	model, ok := catalog.Lookup(p.Name, p.BaseURL, id)
	return ok && containsFold(model.Modalities.Output, "image")
}

func isProviderAutoModel(p *config.Provider, id string) bool {
	return p != nil && p.IsChatGPTSub() && strings.TrimSpace(id) == AutoModel
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), want) {
			return true
		}
	}
	return false
}
