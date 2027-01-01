package imagegen

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"solomon/internal/llm/transport"
)

type imagesAPI struct {
	client       openai.Client
	httpClient   *http.Client
	jsonEdits    bool
	promptAspect bool
	routeBase    string
}

type imagesResponse struct {
	Model string `json:"model"`
	Data  []struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	} `json:"data"`
}

type imageURL struct {
	ImageURL string `json:"image_url"`
}

func (a *imagesAPI) jsonBody(req Request) map[string]any {
	body := map[string]any{"prompt": req.Prompt, "n": 1}
	if req.Model != "" && req.Model != AutoModel {
		body["model"] = req.Model
	}
	switch {
	case req.Aspect.IsZero():
	case a.promptAspect:
		body["prompt"] = req.Prompt + req.Aspect.promptSuffix()
	case isOpenAIImageModel(req.Model):
		body["size"] = req.Aspect.openAISize(req.Model)
	default:
		body["aspect_ratio"] = req.Aspect.String()
	}
	if req.Quality != "" {
		body["quality"] = req.Quality
	}
	return body
}

func (a *imagesAPI) post(ctx context.Context, path string, body any, res *imagesResponse) error {
	var opts []option.RequestOption
	if a.routeBase != "" {
		opts = append(opts, option.WithBaseURL(a.routeBase))
	}
	return transport.DescribeOpenAIError(a.client.Post(ctx, path, body, res, opts...))
}

func (a *imagesAPI) Generate(ctx context.Context, req Request) (Image, error) {
	var res imagesResponse
	switch {
	case len(req.References) == 0:
		if err := a.post(ctx, "images/generations", a.jsonBody(req), &res); err != nil {
			return Image{}, err
		}
	case a.jsonEdits:
		refs := make([]imageURL, 0, len(req.References))
		for _, ref := range req.References {
			refs = append(refs, imageURL{ImageURL: ref.DataURL()})
		}
		body := a.jsonBody(req)
		body["images"] = refs
		if err := a.post(ctx, "images/edits", body, &res); err != nil {
			return Image{}, err
		}
	default:
		files := make([]io.Reader, 0, len(req.References))
		for _, ref := range req.References {
			files = append(files, openai.File(bytes.NewReader(ref.Data), ref.Name, ref.MIME))
		}
		edited, err := a.client.Images.Edit(ctx, openai.ImageEditParams{
			Image:   openai.ImageEditParamsImageUnion{OfFileArray: files},
			Prompt:  req.Prompt,
			Model:   openai.ImageModel(req.Model),
			N:       openai.Int(1),
			Size:    openai.ImageEditParamsSize(req.Aspect.openAISize(req.Model)),
			Quality: openai.ImageEditParamsQuality(req.Quality),
		})
		if err != nil {
			return Image{}, transport.DescribeOpenAIError(err)
		}
		res.Model = req.Model
		for _, item := range edited.Data {
			res.Data = append(res.Data, struct {
				B64JSON string `json:"b64_json"`
				URL     string `json:"url"`
			}{B64JSON: item.B64JSON, URL: item.URL})
		}
	}
	return a.decode(ctx, res, req.Model)
}

func (a *imagesAPI) decode(ctx context.Context, res imagesResponse, requested string) (Image, error) {
	model := strings.TrimSpace(res.Model)
	if model == "" {
		model = requested
	}
	for _, item := range res.Data {
		switch {
		case strings.TrimSpace(item.B64JSON) != "":
			data, err := base64.StdEncoding.DecodeString(item.B64JSON)
			if err != nil {
				return Image{}, fmt.Errorf("decode generated image: %w", err)
			}
			return Image{Data: data, Model: model}, nil
		case strings.TrimSpace(item.URL) != "":
			data, err := download(ctx, a.httpClient, item.URL)
			return Image{Data: data, Model: model}, err
		}
	}
	return Image{}, fmt.Errorf("the image API returned no image")
}
