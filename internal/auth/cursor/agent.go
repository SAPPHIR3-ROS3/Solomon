package cursor

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
)

// AgentTool is a tool made available to Cursor's Agent service by Solomon.
type AgentTool struct {
	Name, Description string
	Schema            []byte
}

type AgentImage struct {
	Data           []byte
	Mime, Filename string
}

type AgentEvent struct {
	Text, Thinking string
	Unknown        string
	Ended          bool
	Tool           *AgentToolCall
	Context        *AgentExecRequest
	MCPState       *AgentExecRequest
	KV             *AgentKVRequest
	Native         *AgentNativeRequest
	Query          *AgentQueryRequest
	Image          *AgentImageResult
	Usage          ChatUsage
	Err            error
}

type AgentExecRequest struct {
	ID     uint32
	ExecID string
}
type AgentNativeRequest struct {
	AgentExecRequest
	Kind                                    string
	ResultField, RejectedField, ReasonField int
	Path                                    string
	Data                                    []byte
}
type AgentQueryRequest struct {
	ID          uint32
	Kind        int
	Description string
}
type AgentKVRequest struct {
	ID               uint32
	BlobID, BlobData []byte
	Set              bool
}

type AgentToolCall struct {
	ID, Name, Arguments, ExecID string
	ExecNumber                  uint32
}

type AgentSession struct {
	writer       *io.PipeWriter
	cancel       context.CancelFunc
	events       chan AgentEvent
	mu           sync.Mutex
	closed       bool
	blobs        map[string][]byte
	updatedBlobs []string
	sentModel    string
	host         string
}

// OpenAgentSession uses Cursor's subscription Agent Connect endpoint directly.
// The API key is exchanged for a short-lived access token; no local Cursor
// process, CLI config or sidecar participates in the request.
type AgentModelParam struct {
	ID    string
	Value string
}

func OpenAgentSession(ctx context.Context, apiKey, model, system, user string, params []AgentModelParam, tools []AgentTool, history [][]byte, images []AgentImage) (*AgentSession, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("Cursor Agent: missing subscription API key")
	}
	access, err := agentAccessToken(ctx, apiKey)
	if err != nil {
		return nil, fmt.Errorf("Cursor Agent token exchange: %w", err)
	}
	endpoint, err := discoverAgentURL(ctx, access)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, fmt.Errorf("Cursor Agent: invalid service endpoint")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/agent.v1.AgentService/Run"
	parsed.RawQuery = ""
	streamCtx, cancel := context.WithCancel(ctx)
	reader, writer := io.Pipe()
	req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, parsed.String(), reader)
	if err != nil {
		cancel()
		reader.Close()
		writer.Close()
		return nil, err
	}
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/connect+proto")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("X-Request-Id", newCursorID())
	req.Header.Set("TE", "trailers")
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("X-Ghost-Mode", "true")
	req.Header.Set("X-Cursor-Client-Version", agentClientVersion())
	req.Header.Set("X-Cursor-Client-Type", "cli")
	req.Header.Set("X-Cursor-Streaming", "true")
	req.Header.Set("Connect-Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "connect-es/1.6.1")
	prefix := access
	if len(prefix) > 15 {
		prefix = prefix[:15]
	}
	req.Header.Set("Cookie", "CursorCookie=Cookie-"+prefix)
	payload, blobs, err := agentRunRequest(model, system, user, params, tools, history, images)
	if err != nil {
		cancel()
		reader.Close()
		writer.Close()
		return nil, err
	}
	s := &AgentSession{writer: writer, cancel: cancel, events: make(chan AgentEvent, 64), blobs: blobs, sentModel: ResolveAgentModelID(model), host: parsed.Host}
	go s.readResponse(req)
	if err := s.Write(payload); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

var (
	agentAuthMu        sync.Mutex
	agentAuthKey       string
	agentAuthAccess    string
	agentAuthUntil     time.Time
	agentEndpoint      string
	agentEndpointUntil time.Time
	agentTransport     = &http2.Transport{ReadIdleTimeout: 30 * time.Second, PingTimeout: 15 * time.Second}
)

func clearAgentAccess() {
	agentAuthMu.Lock()
	agentAuthAccess = ""
	agentAuthUntil = time.Time{}
	agentAuthMu.Unlock()
}

func agentAccessToken(ctx context.Context, apiKey string) (string, error) {
	agentAuthMu.Lock()
	if agentAuthKey == apiKey && agentAuthAccess != "" && time.Now().Before(agentAuthUntil) {
		tok := agentAuthAccess
		agentAuthMu.Unlock()
		return tok, nil
	}
	agentAuthMu.Unlock()
	tokens, err := Refresh(ctx, apiKey)
	if err != nil {
		return "", err
	}
	until := tokens.ExpiresAt
	if until.IsZero() || until.Before(time.Now().Add(time.Minute)) {
		until = time.Now().Add(20 * time.Minute)
	}
	agentAuthMu.Lock()
	agentAuthKey = apiKey
	agentAuthAccess = tokens.AccessToken
	agentAuthUntil = until
	agentAuthMu.Unlock()
	return tokens.AccessToken, nil
}

func discoverAgentURL(ctx context.Context, access string) (string, error) {
	agentAuthMu.Lock()
	if agentEndpoint != "" && time.Now().Before(agentEndpointUntil) {
		endpoint := agentEndpoint
		agentAuthMu.Unlock()
		return endpoint, nil
	}
	agentAuthMu.Unlock()
	requestCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, "https://api2.cursor.sh/aiserver.v1.ServerConfigService/GetServerConfig", strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("X-Cursor-Client-Type", "cli")
	req.Header.Set("X-Cursor-Client-Version", agentClientVersion())
	resp, err := networkhttp.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("Cursor Agent service discovery: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Cursor Agent service discovery HTTP %d: %s", resp.StatusCode, clipChatBody(body))
	}
	var result struct {
		AgentURLConfig struct {
			AgentNURL string `json:"agentnUrl"`
			AgentURL  string `json:"agentUrl"`
		} `json:"agentUrlConfig"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("Cursor Agent service discovery: %w", err)
	}
	endpoint := firstNonEmpty(result.AgentURLConfig.AgentURL, result.AgentURLConfig.AgentNURL)
	if endpoint == "" {
		return "", fmt.Errorf("Cursor Agent service discovery returned no endpoint")
	}
	agentAuthMu.Lock()
	agentEndpoint = endpoint
	agentEndpointUntil = time.Now().Add(30 * time.Minute)
	agentAuthMu.Unlock()
	return endpoint, nil
}

func agentToolWire(tool AgentTool) []byte {
	var def []byte
	def = append(def, pbString(1, tool.Name)...)
	def = append(def, pbString(2, tool.Description)...)
	def = append(def, pbString(4, "solomon")...)
	def = append(def, pbString(5, tool.Name)...)
	def = append(def, pbString(6, string(tool.Schema))...)
	return def
}

// ResolveAgentModelID converts Solomon's catalog ID to the Agent service slug,
// preserving variant suffixes. The catalog prefixes Grok IDs with "cursor-".
func ResolveAgentModelID(model string) string {
	model = strings.TrimSpace(model)
	if i := strings.IndexAny(model, "[(:"); i > 0 {
		model = strings.TrimSpace(model[:i])
	}
	if strings.HasPrefix(strings.ToLower(model), "cursor-grok") {
		return stripCursorModelPrefix(model)
	}
	return model
}

func AgentWireModel(id string) string {
	return ResolveAgentModelID(cursorBaseModelID(id))
}

func EncodeRequestedModel(model string, params []AgentModelParam) []byte {
	requested := pbString(1, ResolveAgentModelID(model))
	for _, param := range params {
		id := strings.TrimSpace(param.ID)
		if id == "" {
			continue
		}
		requested = append(requested, pbBytes(3, append(pbString(1, id), pbString(2, param.Value)...))...)
	}
	return requested
}

func agentRunRequest(model, system, user string, params []AgentModelParam, tools []AgentTool, history [][]byte, images []AgentImage) ([]byte, map[string][]byte, error) {
	model = ResolveAgentModelID(model)
	blobs := make(map[string][]byte, len(history))
	var state []byte
	for _, message := range history {
		if !json.Valid(message) {
			return nil, nil, fmt.Errorf("Cursor Agent history contains invalid JSON")
		}
		id := sha256.Sum256(message)
		blobs[hex.EncodeToString(id[:])] = append([]byte(nil), message...)
		state = append(state, pbBytes(1, id[:])...)
	}
	action := pbBytes(1, pbBytes(1, userTurnMessage(user, images)))
	details := append(pbString(1, model), pbString(3, model)...)
	details = append(details, pbString(4, model)...)
	var run []byte
	run = append(run, pbBytes(1, state)...)
	run = append(run, pbBytes(2, action)...)
	run = append(run, pbBytes(3, details)...)
	if len(tools) > 0 {
		var defs []byte
		for _, tool := range tools {
			defs = append(defs, pbBytes(1, agentToolWire(tool))...)
		}
		run = append(run, pbBytes(4, defs)...)
	}
	run = append(run, pbString(5, newCursorID())...)
	run = append(run, pbBytes(9, EncodeRequestedModel(model, params))...)
	_ = system // supplied in RequestContext, not the RunRequest
	return pbBytes(1, run), blobs, nil
}

func userTurnMessage(text string, images []AgentImage) []byte {
	msg := append(pbString(1, text), pbString(2, newCursorID())...)
	if len(images) == 0 {
		return msg
	}
	var selected []byte
	for _, image := range images {
		item := append(pbString(2, newCursorID()), pbString(3, image.Filename)...)
		item = append(item, pbString(7, image.Mime)...)
		item = append(item, pbBytes(8, image.Data)...)
		selected = append(selected, pbBytes(1, item)...)
	}
	return append(msg, pbBytes(3, selected)...)
}

func (s *AgentSession) Continue(text string, images []AgentImage) error {
	return s.Write(pbBytes(4, pbBytes(1, pbBytes(1, userTurnMessage(text, images)))))
}

func (s *AgentSession) Write(payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	_, err := s.writer.Write(connectFrame(payload))
	return err
}

// Next returns the next event, or a networkhttp.IdleError after a silence of
// idle; zero waits without a limit.
func (s *AgentSession) Next(ctx context.Context, idle time.Duration) (AgentEvent, bool) {
	if err := ctx.Err(); err != nil {
		return AgentEvent{Err: err}, true
	}
	var silent <-chan time.Time
	if idle > 0 {
		timer := time.NewTimer(idle)
		defer timer.Stop()
		silent = timer.C
	}
	select {
	case <-silent:
		return AgentEvent{Err: &networkhttp.IdleError{Limit: idle}}, true
	case <-ctx.Done():
		return AgentEvent{Err: ctx.Err()}, true
	case event, ok := <-s.events:
		if err := ctx.Err(); err != nil {
			return AgentEvent{Err: err}, true
		}
		return event, ok
	}
}

// LatestAssistantText returns the text in the newest assistant message Cursor
// persisted during this session. Some Agent responses persist their final
// message in the KV store without sending a text-delta event.
func (s *AgentSession) LatestAssistantText() (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.Lock()
	ids := append([]string(nil), s.updatedBlobs...)
	blobs := make([][]byte, len(ids))
	for i, id := range ids {
		blobs[i] = s.blobs[id]
	}
	s.mu.Unlock()
	for i := len(blobs) - 1; i >= 0; i-- {
		text, isAssistant := assistantMessageText(blobs[i])
		if isAssistant {
			return text, text != ""
		}
	}
	return "", false
}

func (s *AgentSession) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
		s.writer.Close()
	}
	s.mu.Unlock()
}

func (s *AgentSession) emit(ctx context.Context, event AgentEvent) bool {
	select {
	case s.events <- event:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *AgentSession) readResponse(req *http.Request) {
	defer close(s.events)
	client := req.Header.Get("X-Cursor-Client-Version")
	resp, err := agentTransport.RoundTrip(req)
	if err != nil {
		s.emit(req.Context(), AgentEvent{Err: fmt.Errorf("Cursor Agent transport (model=%q host=%q client=%q): %w", s.sentModel, s.host, client, err)})
		return
	}
	defer resp.Body.Close()
	resp.Request = req
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			clearAgentAccess()
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		s.emit(req.Context(), AgentEvent{Err: &AgentResponseError{StatusCode: resp.StatusCode, message: fmt.Sprintf("Cursor Agent HTTP (%s): %s", s.responseContext(resp, client, nil), cursorDiagnosticText(string(body)))}})
		return
	}
	for {
		var header [5]byte
		if _, err := io.ReadFull(resp.Body, header[:]); err != nil {
			if err != io.EOF {
				s.emit(req.Context(), AgentEvent{Err: fmt.Errorf("Cursor Agent stream: %w", err)})
			}
			return
		}
		size := binary.BigEndian.Uint32(header[1:])
		if size > 16<<20 {
			s.emit(req.Context(), AgentEvent{Err: fmt.Errorf("Cursor Agent frame too large")})
			return
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(resp.Body, payload); err != nil {
			s.emit(req.Context(), AgentEvent{Err: err})
			return
		}
		if header[0]&1 != 0 {
			gz, err := gzip.NewReader(bytes.NewReader(payload))
			if err != nil {
				s.emit(req.Context(), AgentEvent{Err: err})
				return
			}
			payload, err = io.ReadAll(io.LimitReader(gz, 16<<20))
			gz.Close()
			if err != nil {
				s.emit(req.Context(), AgentEvent{Err: err})
				return
			}
		}
		if header[0]&2 != 0 {
			if err := s.trailerError(payload, resp, client); err != nil {
				s.emit(req.Context(), AgentEvent{Err: err})
			}
			return
		}
		if !s.emit(req.Context(), DecodeAgentServerMessage(payload)) {
			return
		}
	}
}

func agentClientVersion() string {
	// Cursor's Agent service requires the cli- protocol prefix. This is only a
	// wire identity; Solomon never launches or reads the Cursor CLI.
	version := strings.TrimSpace(os.Getenv("CURSOR_AGENT_CLIENT_VERSION"))
	if version == "" {
		version = "2026.10.19-6bbf2c4"
	}
	if !strings.HasPrefix(version, "cli-") {
		version = "cli-" + version
	}
	return version
}
