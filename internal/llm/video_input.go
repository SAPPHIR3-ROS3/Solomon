package llm

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/packages/param"
)

const (
	inlineVideoBytes    = 20 << 20
	dashScopeVideoBytes = 7 << 20
	videoLookupTimeout  = 5 * time.Second
)

type VideoInput struct {
	MIMEs    map[string]string
	MaxBytes int64

	countOnly bool
	used      int64
	sent      bool
}

type videoHost struct {
	domains []string
	input   VideoInput
}

var videoHosts = []videoHost{
	{[]string{"openrouter.ai"}, VideoInput{MaxBytes: inlineVideoBytes, MIMEs: map[string]string{
		video.MIMEMP4: "video/mp4", video.MIMEQuickTime: "video/mov", video.MIMEWebM: "video/webm"}}},
	{[]string{"moonshot.ai", "moonshot.cn", "kimi.com"}, VideoInput{MaxBytes: inlineVideoBytes, MIMEs: map[string]string{
		video.MIMEMP4: "video/mp4", video.MIMEQuickTime: "video/mov", video.MIMEWebM: "video/webm"}}},
	{[]string{"xiaomimimo.com"}, VideoInput{MaxBytes: inlineVideoBytes, MIMEs: map[string]string{
		video.MIMEMP4: "video/mp4", video.MIMEQuickTime: "video/quicktime"}}},
	{[]string{"aliyuncs.com"}, VideoInput{MaxBytes: dashScopeVideoBytes, MIMEs: map[string]string{
		video.MIMEMP4: "video/mp4"}}},
}

var rejectedVideoModels sync.Map

func ProviderVideoInput(baseURL string) (VideoInput, bool) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return VideoInput{}, false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, known := range videoHosts {
		for _, domain := range known.domains {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return known.input, true
			}
		}
	}
	return VideoInput{}, false
}

func CatalogVideoInput(provider, baseURL string) func(context.Context, string) (VideoInput, bool) {
	input, ok := ProviderVideoInput(baseURL)
	if !ok {
		return nil
	}
	return func(ctx context.Context, model string) (VideoInput, bool) {
		if strings.HasPrefix(model, "openrouter/") {
			return VideoInput{}, false
		}
		ctx, cancel := context.WithTimeout(ctx, videoLookupTimeout)
		defer cancel()
		catalog, err := modelsdev.Load(ctx)
		if err != nil {
			return VideoInput{}, false
		}
		known, ok := catalog.Lookup(provider, baseURL, model)
		return input, ok && slices.Contains(known.Modalities.Input, "video")
	}
}

func (b *OpenAIBackend) videoInput(ctx context.Context, req TurnRequest) *VideoInput {
	if b.VideoInput == nil || !images.HasVideo(req.ImageFiles) {
		return nil
	}
	if _, rejected := rejectedVideoModels.Load(b.VideoKey + "\x00" + req.Model); rejected {
		return nil
	}
	input, ok := b.VideoInput(ctx, req.Model)
	if !ok {
		return nil
	}
	return &input
}

func (b *OpenAIBackend) rejectVideo(model string) {
	rejectedVideoModels.Store(b.VideoKey+"\x00"+model, struct{}{})
}

func videoRefused(err error) bool {
	_, status, _ := ClassifyAPIError(err, false)
	switch status {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

func (v *VideoInput) accepts(path string) bool {
	if v == nil {
		return false
	}
	if v.countOnly {
		return true
	}
	detected, ok := video.FileMIME(path)
	if !ok || v.MIMEs[detected] == "" {
		return false
	}
	stat, err := os.Stat(path)
	if err != nil || v.used+stat.Size() > v.MaxBytes {
		return false
	}
	v.used += stat.Size()
	return true
}

func (v *VideoInput) part(path string) *openai.ChatCompletionContentPartUnionParam {
	address := "data:video/mp4;base64,"
	if !v.countOnly {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		detected, _ := video.MIME(data)
		address = "data:" + v.MIMEs[detected] + ";base64," + base64.StdEncoding.EncodeToString(data)
		v.sent = true
	}
	part := param.Override[openai.ChatCompletionContentPartUnionParam](map[string]any{
		"type":      "video_url",
		"video_url": map[string]string{"url": address},
	})
	return &part
}
