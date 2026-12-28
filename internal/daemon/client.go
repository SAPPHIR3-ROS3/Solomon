package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/gorilla/websocket"
)

var ErrRefused = errors.New("the Solomon daemon refused the request")

type Refusal struct {
	Status  int
	Message string
	Body    []byte
}

func (r *Refusal) Error() string {
	if r.Message == "" {
		return fmt.Sprintf("%v: %d %s", ErrRefused, r.Status, http.StatusText(r.Status))
	}
	return fmt.Sprintf("%v: %s", ErrRefused, r.Message)
}

func (r *Refusal) Unwrap() error { return ErrRefused }

// HTTP talks to the local daemon directly: never through a proxy and never
// through networkhttp, which would relay the relay.
var HTTP = &http.Client{
	Transport:     &http.Transport{Proxy: nil, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Ensure starts the daemon. Only processes that may start one set it.
var Ensure func(context.Context) error

var known struct {
	sync.Mutex
	url   string
	until time.Time
}

func Base(ctx context.Context) (string, error) {
	known.Lock()
	defer known.Unlock()
	if time.Now().Before(known.until) {
		if known.url == "" {
			return "", config.ErrDaemonOff
		}
		return known.url, nil
	}
	state, err := LoadRunningState(ctx)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	known.until = time.Now().Add(30 * time.Second)
	known.url = ""
	if err != nil || !LocalURL(state.URL) {
		return "", config.ErrDaemonOff
	}
	known.url = strings.TrimRight(state.URL, "/")
	return known.url, nil
}

func Forget() {
	known.Lock()
	known.until = time.Time{}
	known.Unlock()
}

func SetForTest(url string) {
	known.Lock()
	defer known.Unlock()
	known.url = strings.TrimRight(url, "/")
	known.until = time.Now().Add(time.Hour)
	if url == "" {
		known.until = time.Time{}
	}
}

func JSON(ctx context.Context, method, path string, body, out any) error {
	base, err := Base(ctx)
	if err != nil {
		return err
	}
	return JSONAt(ctx, base, method, path, body, out)
}

func JSONAt(ctx context.Context, base, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := HTTP.Do(request)
	if err != nil {
		Forget()
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return RefusalFrom(response)
	}
	if out == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(out)
}

// Call is JSON for commands that need the daemon: it starts the daemon first
// when it is off.
func Call(ctx context.Context, method, path string, body, out any) error {
	if err := ready(ctx); err != nil {
		return err
	}
	return JSON(ctx, method, path, body, out)
}

// Dial opens a websocket to the daemon, starting the daemon when it is off.
func Dial(ctx context.Context, path string) (*websocket.Conn, error) {
	if err := ready(ctx); err != nil {
		return nil, err
	}
	base, err := Base(ctx)
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	connection, response, err := dialer.DialContext(ctx, "ws"+strings.TrimPrefix(base, "http")+path, nil)
	if err == nil {
		return connection, nil
	}
	if response == nil {
		Forget()
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusOK {
		return nil, fmt.Errorf("the running Solomon daemon is older than this command; restart it with: solomon server restart")
	}
	return nil, RefusalFrom(response)
}

func ready(ctx context.Context) error {
	_, err := Base(ctx)
	if err == nil || ctx.Err() != nil || !errors.Is(err, config.ErrDaemonOff) || Ensure == nil {
		return err
	}
	if err := Ensure(ctx); err != nil {
		return fmt.Errorf("the Solomon daemon could not start: %w", err)
	}
	Forget()
	_, err = Base(ctx)
	return err
}

func RefusalFrom(response *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(response.Body, 256<<10))
	refusal := &Refusal{Status: response.StatusCode, Body: data}
	var body struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil {
		refusal.Message = body.Error
	}
	return refusal
}
