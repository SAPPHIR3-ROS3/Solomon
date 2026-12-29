package claude

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

const (
	endTurnTimeout = 5 * time.Second
	stopTimeout    = 5 * time.Second
)

// readReady waits for the sidecar's address and then keeps relaying its messages to Solomon's log.
func readReady(ctx context.Context, r io.Reader) (base string, relayed <-chan struct{}, err error) {
	done := make(chan struct{})
	ready := make(chan string, 1)
	failed := make(chan error, 1)
	go func() {
		defer close(done)
		reader := bufio.NewReader(r)
		started := false
		for {
			line, err := reader.ReadBytes('\n')
			if line = bytes.TrimSpace(line); len(line) > 0 {
				var address readyLine
				if !started && json.Unmarshal(line, &address) == nil && address.BaseURL != "" {
					started = true
					ready <- address.BaseURL
				} else {
					relay(line)
				}
			}
			if err != nil {
				failed <- err
				return
			}
		}
	}()
	select {
	case <-ctx.Done():
		return "", done, fmt.Errorf("Claude sidecar did not become ready: %w", ctx.Err())
	case err := <-failed:
		return "", done, fmt.Errorf("Claude sidecar did not become ready: %w", err)
	case base := <-ready:
		return base, done, nil
	}
}

func relay(line []byte) {
	var message map[string]any
	if err := json.Unmarshal(line, &message); err != nil {
		logging.Report(logging.WARNING_LOG_LEVEL, "Claude sidecar output", map[string]any{"text": string(line)})
		return
	}
	event, _ := message["event"].(string)
	name, _ := message["level"].(string)
	delete(message, "event")
	delete(message, "level")
	level, err := logging.ParseLevel(name)
	if err != nil {
		level = logging.WARNING_LOG_LEVEL
	}
	logging.Report(level, "Claude sidecar: "+event, message)
}

// Reach sends each request to the running sidecar, so a chat survives a sidecar that stopped
// after its backend was created.
func Reach(cwd string) func(*http.Request, func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	return func(req *http.Request, next func(*http.Request) (*http.Response, error)) (*http.Response, error) {
		base, token, err := Ensure(req.Context(), cwd)
		if err != nil {
			return nil, err
		}
		target, err := url.Parse(base)
		if err != nil {
			return nil, err
		}
		req.URL.Scheme, req.URL.Host, req.Host = target.Scheme, target.Host, target.Host
		req.Header.Set("Authorization", "Bearer "+token)
		return next(req)
	}
}

// EndTurn tells the sidecar that no more tool results will come for this turn.
func EndTurn(conversation, reason string) {
	mu.Lock()
	current := running
	mu.Unlock()
	if current == nil {
		return
	}
	if err := current.endTurn(conversation, reason); err != nil {
		logging.Report(logging.WARNING_LOG_LEVEL, "Claude sidecar not told that the turn ended", map[string]any{"chat": logging.ShortID(conversation), "reason": reason, "error": err.Error()})
	}
}

func (s *sidecar) endTurn(conversation, reason string) error {
	ctx, cancel := context.WithTimeout(context.Background(), endTurnTimeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"conversation": conversation, "reason": reason})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/conversations/end", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	resp, err := networkhttp.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(text)))
	}
	return nil
}

// Suggestion waits for the prompt that Claude expects next in an idle conversation.
func Suggestion(ctx context.Context, conversation string) (string, error) {
	mu.Lock()
	current := running
	mu.Unlock()
	if current == nil {
		return "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, current.base+"/conversations/suggestion?conversation="+url.QueryEscape(conversation), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+current.token)
	resp, err := networkhttp.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Claude sidecar suggestion: status %d", resp.StatusCode)
	}
	var body struct {
		Suggestion string `json:"suggestion"`
	}
	err = json.NewDecoder(resp.Body).Decode(&body)
	return body.Suggestion, err
}

// stop closes stdin, so the sidecar ends its Claude processes and removes their transcripts.
func (s *sidecar) stop() {
	_ = s.stdin.Close()
	select {
	case <-s.done:
	case <-time.After(stopTimeout):
		logging.ProcessTermination(s.cmd.Process.Pid, "claude.sidecar.stop", "did not exit in time")
		_ = killProcess(s.cmd)
	}
}

func StopForTest() {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
}
