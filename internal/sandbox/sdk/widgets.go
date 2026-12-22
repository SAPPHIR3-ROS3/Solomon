package sdk

import "encoding/json"

type WidgetRequest struct {
	Items []string `json:"items"`
	HTML  string   `json:"html,omitempty"`
	Title string   `json:"title,omitempty"`
}

type WidgetItem struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	MIME      string `json:"mime"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

type Widget struct {
	ID        string       `json:"id"`
	Type      string       `json:"type"`
	Title     string       `json:"title,omitempty"`
	CreatedAt string       `json:"created_at"`
	Embed     string       `json:"embed"`
	Valid     bool         `json:"valid"`
	Error     string       `json:"error,omitempty"`
	Items     []WidgetItem `json:"items"`
}

type Widgets struct {
	Widgets []Widget `json:"widgets"`
	Count   int      `json:"count"`
}

func CreateWidget(req WidgetRequest, intent string) (Widget, error) {
	var result Widget
	raw, err := callTool("createWidget", map[string]any{"items": req.Items, "html": req.HTML, "title": req.Title, "intent": intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
		result.Valid = err == nil
	}
	return result, err
}

func ListWidgets(intent string) (Widgets, error) {
	var result Widgets
	raw, err := callTool("listWidgets", map[string]any{"intent": intent})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}
