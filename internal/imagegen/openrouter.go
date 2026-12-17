package imagegen

import (
	"context"
	"fmt"

	"github.com/openai/openai-go/v2"
)

type openRouterAPI struct {
	client openai.Client
}

type openRouterResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Images []struct {
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"images"`
		} `json:"message"`
	} `json:"choices"`
}

func (a *openRouterAPI) Generate(ctx context.Context, req Request) (Image, error) {
	content := []map[string]any{{"type": "text", "text": req.Prompt}}
	for _, ref := range req.References {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": ref.dataURL()}})
	}
	body := map[string]any{
		"model":      req.Model,
		"messages":   []map[string]any{{"role": "user", "content": content}},
		"modalities": []string{"image", "text"},
	}
	if !req.Aspect.IsZero() {
		body["image_config"] = map[string]string{"aspect_ratio": req.Aspect.Nearest(openRouterAspectRatios)}
	}
	var res openRouterResponse
	if err := a.client.Post(ctx, "chat/completions", body, &res); err != nil {
		return Image{}, err
	}
	model := res.Model
	if model == "" {
		model = req.Model
	}
	for _, choice := range res.Choices {
		for _, image := range choice.Message.Images {
			data, err := decodeDataURL(image.ImageURL.URL)
			return Image{Data: data, Model: model}, err
		}
	}
	return Image{}, fmt.Errorf("the model returned no image")
}
