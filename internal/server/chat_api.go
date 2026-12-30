package server

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"

	"context"
	"crypto/sha256"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/cloak"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"strings"
	"sync"
	"time"
)

const (
	chatAPIPath         = "/__solomon/projects"
	maxChatRequestBytes = 120 << 20
	maxChatTitleLength  = 200
	chatTitleTimeout    = 30 * time.Second
)

type chatAPI struct {
	ActiveServerSettings func() map[string]any
	daemonCtx            context.Context
	activeMu             sync.Mutex
	active               map[string]*chatRun
	rateLimitSchedules   map[string]*rateLimitSchedule
	stoppedRequests      map[string]struct{}
	suggestions          map[string]*promptSuggestion
	atMentionIndex       *atmention.IndexCache
	browsers             *cloak.Sessions
	webAccess            webaccess.Broker
	secretRequests       secretrequest.Broker
	webApprovalToken     string
	widgetTraffic        widgetTraffic
	clients              localClients
}

func newChatAPI(daemonCtx context.Context) *chatAPI {
	return &chatAPI{
		daemonCtx:          daemonCtx,
		browsers:           cloak.NewSessions(daemonCtx, func() (*cloak.Client, error) { return cloak.NewClient(cloak.Options{WebPolicy: true}) }),
		active:             make(map[string]*chatRun),
		rateLimitSchedules: make(map[string]*rateLimitSchedule),
		stoppedRequests:    make(map[string]struct{}),
		suggestions:        make(map[string]*promptSuggestion),
		atMentionIndex:     atmention.NewIndexCache(),
	}
}

func (a *chatAPI) beginRun(ctx context.Context, key, requestID string) (*chatRun, bool) {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	_, stopped := a.stoppedRequests[chatRequestKey(key, requestID)]
	if _, ok := a.active[key]; ok || stopped || ctx.Err() != nil {
		return nil, false
	}
	a.cancelRateLimitScheduleLocked(key)
	a.dropSuggestionLocked(key)
	run := newChatRun(a.daemonCtx)
	logging.Diagnostic("chat run started", map[string]any{"run_id": fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:16], "chat": runChat(key)})
	a.active[key] = run
	return run, true
}

func (a *chatAPI) finishRun(key string, run *chatRun) {
	logging.Diagnostic("chat run finished", map[string]any{"run_id": fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:16], "chat": runChat(key), "duration_ms": time.Since(run.startedAt).Milliseconds(), "canceled": run.ctx.Err() != nil})
	a.activeMu.Lock()
	if a.active[key] == run {
		delete(a.active, key)
	}
	run.finish()
	a.activeMu.Unlock()
}

func runChat(key string) string {
	_, chatID, _ := strings.Cut(key, "\x00")
	return logging.ShortID(chatID)
}

func (a *chatAPI) runActive(key string) bool {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	_, ok := a.active[key]
	return ok
}

func chatRequestKey(key, id string) string {
	if id == "" || len(id) > 80 {
		return ""
	}
	return key + "\x00" + id
}

func (a *chatAPI) cancelRun(key, requestID string) bool {
	a.activeMu.Lock()
	if requestKey := chatRequestKey(key, requestID); requestKey != "" {
		if _, exists := a.stoppedRequests[requestKey]; !exists {
			a.stoppedRequests[requestKey] = struct{}{}
			time.AfterFunc(time.Minute, func() {
				a.activeMu.Lock()
				delete(a.stoppedRequests, requestKey)
				a.activeMu.Unlock()
			})
		}
	}
	run, ok := a.active[key]
	scheduled := a.rateLimitSchedules[key] != nil
	a.cancelRateLimitScheduleLocked(key)
	if ok {
		run.cancel()
	}
	a.activeMu.Unlock()
	if !ok {
		return scheduled
	}
	logging.Diagnostic("chat run cancellation requested", map[string]any{"run_id": fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:16], "chat": runChat(key)})
	return true
}

func (a *chatAPI) getRun(key string) *chatRun {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	return a.active[key]
}

func loadChatRuntimeConfig() (*config.Root, *config.Provider, error) {
	cfg, err := config.LoadOptional()
	if err != nil {
		return nil, nil, err
	}
	return runtimeProvider(cfg)
}

func runtimeProvider(cfg *config.Root) (*config.Root, *config.Provider, error) {
	if err := config.SetupError(cfg); err != nil {
		return nil, nil, err
	}
	prov, err := config.ResolveProvider(cfg)
	if err != nil {
		return nil, nil, err
	}
	return cfg, prov, nil
}
