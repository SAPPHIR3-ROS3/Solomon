package stream

import (
	"encoding/json"
	"strings"

	"solomon/internal/llm/apitype"
)

func reportSidecar(raw string, opts apitype.StreamOpts) {
	if !strings.Contains(raw, `"solomon_`) {
		return
	}
	var chunk struct {
		Queue   *apitype.QueueStatus `json:"solomon_queue"`
		Session *string              `json:"solomon_session"`
	}
	if json.Unmarshal([]byte(raw), &chunk) != nil {
		return
	}
	if chunk.Queue != nil && opts.OnQueue != nil {
		opts.OnQueue(*chunk.Queue)
	}
	if chunk.Session != nil && opts.OnSession != nil {
		opts.OnSession(*chunk.Session)
	}
}
