package server

import (
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

var clientPageLoadReason = regexp.MustCompile(`^[a-z0-9-]{0,40}$`)
var clientPageLoadWindow struct {
	sync.Mutex
	started time.Time
	count   int
}

func handleClientPageLoad(w http.ResponseWriter, r *http.Request) {
	var event struct {
		Navigation string `json:"navigation"`
		Reason     string `json:"reason"`
		HiddenMS   int64  `json:"hidden_ms"`
		Standalone bool   `json:"standalone"`
		Visible    bool   `json:"visible"`
		NewSession bool   `json:"new_session"`
	}
	if err := decodeJSONBody(w, r, &event, 512); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch event.Navigation {
	case "navigate", "reload", "back_forward", "prerender", "unknown":
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !clientPageLoadReason.MatchString(event.Reason) || event.HiddenMS < -1 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	clientPageLoadWindow.Lock()
	if time.Since(clientPageLoadWindow.started) >= time.Minute {
		clientPageLoadWindow.started = time.Now()
		clientPageLoadWindow.count = 0
	}
	allowed := clientPageLoadWindow.count < 20
	if allowed {
		clientPageLoadWindow.count++
	}
	clientPageLoadWindow.Unlock()
	if allowed {
		logging.Diagnostic("GUI page load", map[string]any{
			"request_id":  logging.RequestID(r.Context()),
			"navigation":  event.Navigation,
			"reason":      event.Reason,
			"hidden_ms":   event.HiddenMS,
			"standalone":  event.Standalone,
			"visible":     event.Visible,
			"new_session": event.NewSession,
			"client":      clientPlatform(r.UserAgent()),
		})
	}
	w.WriteHeader(http.StatusAccepted)
}

func clientPlatform(agent string) string {
	agent = strings.ToLower(agent)
	switch {
	case strings.Contains(agent, "iphone"):
		return "iphone"
	case strings.Contains(agent, "ipad"):
		return "ipad"
	case strings.Contains(agent, "android"):
		return "android"
	case strings.Contains(agent, "macintosh") && strings.Contains(agent, "mobile"):
		return "ipad"
	default:
		return "desktop"
	}
}

func ClientPageLoadForTest() http.Handler { return http.HandlerFunc(handleClientPageLoad) }
