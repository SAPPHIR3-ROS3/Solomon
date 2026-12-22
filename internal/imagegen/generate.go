package imagegen

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/openai/openai-go/v2"
)

const maxImageBytes = 64 << 20

// Reference is an input image that guides or is edited by the generation.
type Reference struct {
	Data []byte
	MIME string
	Name string
}

// Request describes one image generation.
type Request struct {
	Model      string
	Prompt     string
	References []Reference
	Aspect     Aspect
	Quality    string
}

// Image is one generated image and the model that actually produced it.
type Image struct {
	Data  []byte
	Model string
}

// Generator produces one encoded image for a request.
type Generator interface {
	Generate(ctx context.Context, req Request) (Image, error)
}

// NewGenerator selects the image API matching the provider.
func NewGenerator(p *config.Provider, client openai.Client, httpClient *http.Client) (Generator, error) {
	if p == nil {
		return nil, fmt.Errorf("nil provider")
	}
	switch {
	case p.IsChatGPTSub():
		return &imagesAPI{client: client, httpClient: httpClient, jsonEdits: true, promptAspect: true, routeBase: codexImagesBase(p.BaseURL)}, nil
	case isOpenRouter(p.BaseURL):
		return &openRouterAPI{client: client, httpClient: httpClient}, nil
	case p.IsClaudeSub(), p.IsCursorSub(), p.IsAnthropic():
		return nil, fmt.Errorf("image generation is not supported for provider %s", p.Name)
	default:
		return &imagesAPI{client: client, httpClient: httpClient}, nil
	}
}

// codexImagesBase maps the Codex chat base (…/codex/v1) to the image routes root (…/codex/).
func codexImagesBase(baseURL string) string {
	return strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1") + "/"
}

func isOpenRouter(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "openrouter.ai")
}

// LoadReference reads a local image used as generation input.
func LoadReference(path string) (Reference, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Reference{}, err
	}
	if info.Size() > maxImageBytes {
		return Reference{}, fmt.Errorf("reference image %s is too large", filepath.Base(path))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Reference{}, err
	}
	return Reference{Data: data, MIME: http.DetectContentType(data), Name: filepath.Base(path)}, nil
}

// DataURL encodes the image as a base64 data URL.
func (r Reference) DataURL() string {
	return "data:" + r.MIME + ";base64," + base64.StdEncoding.EncodeToString(r.Data)
}

func decodeDataURL(raw string) ([]byte, error) {
	comma := strings.Index(raw, ",")
	if !strings.HasPrefix(raw, "data:") || comma < 0 || !strings.Contains(raw[:comma], ";base64") {
		return nil, fmt.Errorf("unsupported image data URL")
	}
	return base64.StdEncoding.DecodeString(raw[comma+1:])
}

func download(ctx context.Context, httpClient *http.Client, url string) ([]byte, error) {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download generated image: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("generated image is too large")
	}
	return data, nil
}
