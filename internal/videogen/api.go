package videogen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/openai/openai-go/v3/option"
	"solomon/internal/imagegen"
	"solomon/internal/llm/transport"
)

// job is the state shared by the OpenAI and OpenRouter video APIs.
type job struct {
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	Model        string          `json:"model"`
	PollingURL   string          `json:"polling_url"`
	UnsignedURLs []string        `json:"unsigned_urls"`
	Error        json.RawMessage `json:"error"`
	Usage        struct {
		Cost float64 `json:"cost"`
	} `json:"usage"`
}

func (j job) completed() bool {
	return slices.Contains([]string{"completed", "succeeded"}, strings.ToLower(j.Status))
}

func (j job) failed() bool {
	return slices.Contains([]string{"failed", "cancelled", "canceled", "expired", "error"}, strings.ToLower(j.Status))
}

func (j job) reason() string {
	var text string
	if json.Unmarshal(j.Error, &text) == nil && text != "" {
		return text
	}
	var detail struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(j.Error, &detail) == nil && detail.Message != "" {
		return detail.Message
	}
	return "the provider gave no reason"
}

func (g *Generator) submit(ctx context.Context, req Request) (job, error) {
	var body any
	var err error
	if g.openRouter {
		body = openRouterBody(req)
	} else if body, err = openAIBody(req); err != nil {
		return job{}, err
	}
	var out job
	err = g.client.Post(ctx, "videos", body, &out)
	return out, transport.DescribeOpenAIError(err)
}

func (g *Generator) poll(ctx context.Context, current job) (job, error) {
	path := "videos/" + url.PathEscape(current.ID)
	if g.trusted(current.PollingURL) {
		path = current.PollingURL
	}
	var out job
	if err := g.get(ctx, path, &out); err != nil {
		return job{}, err
	}
	out.ID = current.ID
	if out.PollingURL == "" {
		out.PollingURL = current.PollingURL
	}
	return out, nil
}

// trusted reports whether the API key may be sent to a URL returned by the API.
func (g *Generator) trusted(raw string) bool {
	target, err := url.Parse(raw)
	base, baseErr := url.Parse(g.baseURL)
	if raw == "" || err != nil || baseErr != nil || target.User != nil {
		return false
	}
	if target.Scheme == base.Scheme && strings.EqualFold(target.Host, base.Host) {
		return true
	}
	return g.openRouter && target.Scheme == "https" && isOpenRouterHost(target.Hostname())
}

func (g *Generator) download(ctx context.Context, done job) ([]byte, error) {
	path := "videos/" + url.PathEscape(done.ID) + "/content"
	if len(done.UnsignedURLs) > 0 && g.trusted(done.UnsignedURLs[0]) {
		path = done.UnsignedURLs[0]
	}
	var err error
	for attempt := 1; attempt <= downloadAttempts; attempt++ {
		var data []byte
		if data, err = g.fetch(ctx, path); err == nil {
			return data, nil
		}
		if attempt == downloadAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(PollInterval):
		}
	}
	return nil, err
}

func (g *Generator) get(ctx context.Context, path string, res any, opts ...option.RequestOption) error {
	if target, err := url.Parse(path); err == nil && target.IsAbs() {
		opts = append(opts, option.WithBaseURL(target.Scheme+"://"+target.Host+"/"))
		path = target.RequestURI()
	}
	return transport.DescribeOpenAIError(g.client.Get(ctx, path, nil, res, opts...))
}

func (g *Generator) fetch(ctx context.Context, path string) ([]byte, error) {
	var res *http.Response
	if err := g.get(ctx, path, &res, option.WithHeader("Accept", "*/*")); err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxVideoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxVideoBytes {
		return nil, fmt.Errorf("the video is larger than %d MiB", maxVideoBytes>>20)
	}
	if videoMIME(data) == "" {
		return nil, errors.New("the video API returned something that is not a video")
	}
	return data, nil
}

func openRouterBody(req Request) map[string]any {
	body := map[string]any{"model": req.Model}
	if req.Prompt != "" {
		body["prompt"] = req.Prompt
	}
	if req.Seconds > 0 {
		body["duration"] = req.Seconds
	}
	if !req.Aspect.IsZero() {
		body["aspect_ratio"] = req.Aspect.String()
	}
	if req.Resolution != "" {
		body["resolution"] = req.Resolution
	}
	if req.Audio != nil {
		body["generate_audio"] = *req.Audio
	}
	var frames []map[string]any
	for _, frame := range []struct {
		kind  string
		image *imagegen.Reference
	}{{"first_frame", req.FirstFrame}, {"last_frame", req.LastFrame}} {
		if frame.image != nil {
			entry := imageEntry(*frame.image)
			entry["frame_type"] = frame.kind
			frames = append(frames, entry)
		}
	}
	if len(frames) > 0 {
		body["frame_images"] = frames
	}
	if len(req.References) > 0 {
		references := make([]map[string]any, 0, len(req.References))
		for _, reference := range req.References {
			references = append(references, imageEntry(reference))
		}
		body["input_references"] = references
	}
	return body
}

func imageEntry(image imagegen.Reference) map[string]any {
	return map[string]any{"type": "image_url", "image_url": map[string]string{"url": image.DataURL()}}
}

type formBody struct {
	fields [][2]string
	image  *imagegen.Reference
}

func openAIBody(req Request) (formBody, error) {
	if req.LastFrame != nil || len(req.References) > 1 || (req.FirstFrame != nil && len(req.References) > 0) {
		return formBody{}, errors.New("this provider accepts a single image, used as the first frame")
	}
	if req.Audio != nil {
		return formBody{}, errors.New("this provider has no audio setting")
	}
	size, err := pixelSize(req.Aspect, req.Resolution)
	if err != nil {
		return formBody{}, err
	}
	body := formBody{fields: [][2]string{{"model", req.Model}, {"prompt", req.Prompt}}, image: req.FirstFrame}
	if len(req.References) == 1 {
		body.image = &req.References[0]
	}
	if req.Seconds > 0 {
		body.fields = append(body.fields, [2]string{"seconds", strconv.Itoa(req.Seconds)})
	}
	if size != "" {
		body.fields = append(body.fields, [2]string{"size", size})
	}
	return body, nil
}

func (b formBody) MarshalMultipart() ([]byte, string, error) {
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	for _, field := range b.fields {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return nil, "", err
		}
	}
	if b.image != nil {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", multipart.FileContentDisposition("input_reference", b.image.Name))
		header.Set("Content-Type", b.image.MIME)
		part, err := form.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(b.image.Data); err != nil {
			return nil, "", err
		}
	}
	if err := form.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), form.FormDataContentType(), nil
}
