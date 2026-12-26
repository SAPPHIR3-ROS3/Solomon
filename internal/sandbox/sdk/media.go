package sdk

import "encoding/json"

func ReadBigMedia(path, intent string) (ReadResult, error) {
	raw, err := callTool("readBigMedia", map[string]string{"path": path, "intent": intent})
	if err != nil {
		return ReadResult{}, err
	}
	result, err := unmarshalToolMap(raw)
	if err != nil {
		return ReadResult{}, err
	}
	return parseReadResult(result), nil
}

func ReadVideo(path string, start, end float64, intent string) (ReadResult, error) {
	raw, err := callTool("readVideo", map[string]any{"path": path, "start": start, "end": end, "intent": intent})
	if err != nil {
		return ReadResult{}, err
	}
	result, err := unmarshalToolMap(raw)
	if err != nil {
		return ReadResult{}, err
	}
	return parseReadResult(result), nil
}

func TranscribeVideo(path string, start, end float64, intent string) (string, error) {
	raw, err := callTool("transcribeVideo", map[string]any{"path": path, "start": start, "end": end, "intent": intent})
	if err != nil {
		return "", err
	}
	result, err := unmarshalToolMap(raw)
	if err != nil {
		return "", err
	}
	return parseReadResult(result).Content, nil
}

type ImageRequest struct {
	Prompt      string   `json:"prompt"`
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
	References  []string `json:"references,omitempty"`
	AspectRatio string   `json:"aspectRatio,omitempty"`
	Quality     string   `json:"quality,omitempty"`
}

type ImageResult struct {
	Path      string `json:"path"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	SizeBytes int    `json:"size_bytes"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

type ImageModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Default  bool   `json:"default,omitempty"`
}

type ImageModels struct {
	Models  []ImageModel `json:"models"`
	Count   int          `json:"count"`
	Default *ImageModel  `json:"default,omitempty"`
}

func GenerateImage(req ImageRequest, intent string) (ImageResult, error) {
	var result ImageResult
	raw, err := callTool("generateImage", map[string]any{
		"prompt": req.Prompt, "provider": req.Provider, "model": req.Model, "references": req.References,
		"aspectRatio": req.AspectRatio, "quality": req.Quality, "intent": intent,
	})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

func ListImageModels(intent string) (ImageModels, error) {
	var result ImageModels
	raw, err := callTool("listImageModels", map[string]any{"intent": intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

type CropRequest struct {
	Path        string    `json:"path"`
	AspectRatio string    `json:"aspectRatio"`
	Center      []float64 `json:"center,omitempty"`
	Width       int       `json:"width,omitempty"`
}

type CropResult struct {
	Path         string `json:"path"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	SourceWidth  int    `json:"source_width"`
	SourceHeight int    `json:"source_height"`
}

func CropImage(req CropRequest, intent string) (CropResult, error) {
	var result CropResult
	raw, err := callTool("cropImage", map[string]any{
		"path": req.Path, "aspectRatio": req.AspectRatio, "center": req.Center,
		"width": req.Width, "intent": intent,
	})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

type ExportRequest struct {
	Widget      string   `json:"widget,omitempty"`
	Paths       []string `json:"paths,omitempty"`
	Destination string   `json:"destination,omitempty"`
}

type ExportedFile struct {
	Path      string `json:"path"`
	SizeBytes int    `json:"size_bytes"`
}

type ExportResult struct {
	Files []ExportedFile `json:"files"`
	Count int            `json:"count"`
}

func ExportMedia(req ExportRequest, intent string) (ExportResult, error) {
	var result ExportResult
	raw, err := callTool("exportMedia", map[string]any{"widget": req.Widget, "paths": req.Paths, "destination": req.Destination, "intent": intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}
