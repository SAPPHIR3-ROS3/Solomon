package sdk

import "encoding/json"

type VideoRequest struct {
	Prompt      string   `json:"prompt,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
	FirstFrame  string   `json:"firstFrame,omitempty"`
	LastFrame   string   `json:"lastFrame,omitempty"`
	References  []string `json:"references,omitempty"`
	AspectRatio string   `json:"aspectRatio,omitempty"`
	Seconds     int      `json:"seconds,omitempty"`
	Resolution  string   `json:"resolution,omitempty"`
	Audio       *bool    `json:"audio,omitempty"`
	Job         string   `json:"job,omitempty"`
}

type VideoResult struct {
	Path      string  `json:"path"`
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	Job       string  `json:"job"`
	MIME      string  `json:"mime"`
	SizeBytes int     `json:"size_bytes"`
	CostUSD   float64 `json:"cost_usd"`
}

type VideoModel struct {
	Provider     string            `json:"provider"`
	Model        string            `json:"model"`
	Default      bool              `json:"default,omitempty"`
	AspectRatios []string          `json:"aspect_ratios,omitempty"`
	Seconds      string            `json:"seconds,omitempty"`
	Resolutions  []string          `json:"resolutions,omitempty"`
	Frames       []string          `json:"frames,omitempty"`
	Audio        bool              `json:"audio,omitempty"`
	Requires     []string          `json:"requires,omitempty"`
	Pricing      map[string]string `json:"pricing,omitempty"`
}

type VideoModels struct {
	Models  []VideoModel `json:"models"`
	Count   int          `json:"count"`
	Default *VideoModel  `json:"default,omitempty"`
}

func GenerateVideo(req VideoRequest, intent string) (VideoResult, error) {
	var result VideoResult
	raw, err := callTool("generateVideo", map[string]any{
		"prompt": req.Prompt, "provider": req.Provider, "model": req.Model, "firstFrame": req.FirstFrame, "lastFrame": req.LastFrame,
		"references": req.References, "aspectRatio": req.AspectRatio, "seconds": req.Seconds, "resolution": req.Resolution,
		"audio": req.Audio, "job": req.Job, "intent": intent,
	})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

func ListVideoModels(intent string) (VideoModels, error) {
	var result VideoModels
	raw, err := callTool("listVideoModels", map[string]any{"intent": intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}
