package keeper

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

const (
	callbackEnv = "SOLOMON_VAULT_KEEPER_CALLBACK"
	tokenEnv    = "SOLOMON_VAULT_KEEPER_TOKEN"

	startTimeout = 30 * time.Second
	retryAfter   = 30 * time.Second
)

var ErrPreparing = errors.New("a signed Solomon release that can open the vault is being downloaded; try again shortly")

type report struct {
	Protocol string `json:"protocol"`
	Token    string `json:"token"`
	URL      string `json:"url,omitempty"`
	Error    string `json:"error,omitempty"`
}

type Keeper struct {
	Context context.Context
	Home    string
	Log     string
	Launch  func(context.Context, vault.Launch) (int, error)
	Changed func()

	tasks       sync.WaitGroup
	mu          sync.Mutex
	url         string
	starting    chan struct{}
	downloading bool
	failed      error
	retry       time.Time
}

func (k *Keeper) Base(ctx context.Context) (string, error) {
	k.mu.Lock()
	if k.url == "" && k.starting == nil && !k.downloading && !time.Now().Before(k.retry) {
		k.beginLocked()
	}
	starting := k.starting
	k.mu.Unlock()
	if starting != nil {
		select {
		case <-starting:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	switch {
	case k.url != "":
		return k.url, nil
	case k.downloading:
		return "", ErrPreparing
	case k.failed != nil:
		return "", k.failed
	}
	return "", errors.New("the vault keeper stopped")
}

func (k *Keeper) Go(task func()) { k.tasks.Go(task) }

func (k *Keeper) Wait() { k.tasks.Wait() }

func (k *Keeper) Retry() {
	k.mu.Lock()
	k.retry = time.Time{}
	k.mu.Unlock()
}

func (k *Keeper) beginLocked() {
	path, tag := Cached(k.Home)
	if path == "" {
		k.downloading = true
		k.Go(k.download)
		return
	}
	k.starting = make(chan struct{})
	k.Go(func() { k.start(path, tag) })
}

func (k *Keeper) download() {
	err := Prepare(k.Context, k.Home, nil)
	k.mu.Lock()
	k.downloading = false
	if err != nil {
		k.failLocked(err)
	} else {
		k.beginLocked()
	}
	k.mu.Unlock()
}

func (k *Keeper) failLocked(err error) {
	k.failed, k.retry = err, time.Now().Add(retryAfter)
}

func (k *Keeper) start(path, tag string) {
	started := time.Now()
	url, gone, err := k.run(path, tag)
	k.mu.Lock()
	k.url, k.failed = url, nil
	if err != nil {
		k.failLocked(err)
	}
	close(k.starting)
	k.starting = nil
	k.mu.Unlock()
	if err != nil {
		return
	}
	k.changed()
	k.Go(func() { _ = Prepare(k.Context, k.Home, nil) })
	<-gone
	k.mu.Lock()
	k.url = ""
	if time.Since(started) < retryAfter {
		k.failLocked(fmt.Errorf("the vault keeper of %s stopped", tag))
	}
	k.mu.Unlock()
	k.changed()
}

func (k *Keeper) changed() {
	if k.Changed != nil {
		k.Changed()
	}
}

func (k *Keeper) run(path, tag string) (string, <-chan struct{}, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	token := rand.Text()
	gone := make(chan struct{})
	reports := make(chan report, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got report
		if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&got) != nil || subtle.ConstantTimeCompare([]byte(got.Token), []byte(token)) != 1 {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case reports <- got:
		default:
			http.Error(w, "refused", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		if got.Error != "" {
			return
		}
		<-r.Context().Done()
		close(gone)
	})}
	go func() { _ = server.Serve(listener) }()
	stop := context.AfterFunc(k.Context, func() { _ = server.Close() })
	fail := func(err error) (string, <-chan struct{}, error) {
		stop()
		_ = server.Close()
		return "", nil, err
	}
	ctx, cancel := context.WithTimeout(k.Context, startTimeout)
	defer cancel()
	environment := append(os.Environ(), callbackEnv+"=http://"+listener.Addr().String(), tokenEnv+"="+token)
	if _, err := k.Launch(ctx, vault.Launch{
		Executable: path, Version: tag, Args: []string{"server", Command},
		Env: environment, Dir: k.Home, Log: k.Log, Umask: 0o077,
	}); err != nil {
		return fail(err)
	}
	select {
	case got := <-reports:
		if got.Error != "" {
			return fail(errors.New(got.Error))
		}
		if got.Protocol != Protocol || !strings.HasPrefix(got.URL, "http://127.0.0.1:") {
			return fail(fmt.Errorf("the vault keeper of %s is not compatible with this build", tag))
		}
		k.Go(func() {
			<-gone
			stop()
			_ = server.Close()
		})
		return got.URL, gone, nil
	case <-ctx.Done():
		return fail(fmt.Errorf("the vault keeper of %s did not start", tag))
	}
}

func Serve(ctx context.Context, prepare func(context.Context) (http.Handler, error)) error {
	callback, token := os.Getenv(callbackEnv), os.Getenv(tokenEnv)
	_ = os.Unsetenv(callbackEnv)
	_ = os.Unsetenv(tokenEnv)
	if callback == "" || token == "" {
		return errors.New("only the Solomon daemon starts a vault keeper")
	}
	message := report{Protocol: Protocol, Token: token}
	handler, err := prepare(ctx)
	if err != nil {
		message.Error = err.Error()
		return errors.Join(err, message.send(ctx, callback))
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		message.Error = err.Error()
		return errors.Join(err, message.send(ctx, callback))
	}
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	message.URL = "http://" + listener.Addr().String()
	return message.send(ctx, callback)
}

func (m report) send(ctx context.Context, callback string) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, callback, strings.NewReader(string(data)))
	if err != nil {
		return err
	}
	response, err := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the daemon refused the vault keeper: %s", response.Status)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}
