package imagegen

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v3"
	"solomon/internal/llm/transport"
)

// openRouterRouterPrefix marks the routers, which choose a chat model and are
// not served by the image route.
const openRouterRouterPrefix = "openrouter/"

type openRouterAPI struct {
	client     openai.Client
	httpClient *http.Client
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
	if strings.HasPrefix(req.Model, openRouterRouterPrefix) {
		return a.generateInChat(ctx, req)
	}
	body := map[string]any{"model": req.Model, "prompt": req.Prompt, "n": 1}
	if !req.Aspect.IsZero() {
		body["aspect_ratio"] = req.Aspect.String()
	}
	if req.Quality != "" {
		body["quality"] = req.Quality
	}
	if len(req.References) > 0 {
		references := make([]map[string]any, 0, len(req.References))
		for _, ref := range req.References {
			references = append(references, map[string]any{"type": "image_url", "image_url": map[string]string{"url": ref.DataURL()}})
		}
		body["input_references"] = references
	}
	var res imagesResponse
	if err := a.client.Post(ctx, "images", body, &res); err != nil {
		return Image{}, transport.DescribeOpenAIError(err)
	}
	return (&imagesAPI{httpClient: a.httpClient}).decode(ctx, res, req.Model)
}

func (a *openRouterAPI) generateInChat(ctx context.Context, req Request) (Image, error) {
	content := []map[string]any{{"type": "text", "text": req.Prompt}}
	for _, ref := range req.References {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": ref.DataURL()}})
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
		return Image{}, transport.DescribeOpenAIError(err)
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
