package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"solomon/internal/approvalwait"
	"solomon/internal/logging"
)

const (
	minRecoveryDelay = time.Second
	maxRecoveryDelay = 30 * time.Second
)

// Subscribe subscribes to updates for a resource. For MCP July servers the
// SDK maps this to subscriptions/listen; for legacy servers it uses the
// resources/subscribe request.
func (m *Manager) Subscribe(ctx context.Context, serverName, uri string) error {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return fmt.Errorf("MCP resource subscription requires a URI")
	}
	ss, err := m.sessionFor(ctx, serverName)
	if err != nil {
		return err
	}
	ss.markSubscriptionDesired(uri)
	callCtx, cancel := approvalwait.WithTimeout(ctx, timeoutFor(ss.cfg, m.callTimeout))
	defer cancel()
	if usesModernProtocol(ss) {
		if err := m.subscribeModern(callCtx, ss, uri, 0); err != nil {
			if !isSessionFailure(err) {
				ss.unmarkSubscriptionDesired(uri)
			}
			return err
		}
		return nil
	}
	_, err = withSessionCall(m, callCtx, ss, "resources/subscribe", func(session *sdkmcp.ClientSession) (struct{}, error) {
		return struct{}{}, session.Subscribe(callCtx, &sdkmcp.SubscribeParams{URI: uri})
	})
	if err != nil && !errors.Is(err, ErrServerUnavailable) {
		ss.unmarkSubscriptionDesired(uri)
	}
	return err
}

// Unsubscribe stops a resource subscription.
func (m *Manager) Unsubscribe(ctx context.Context, serverName, uri string) error {
	uri = strings.TrimSpace(uri)
	ss, err := m.sessionFor(ctx, serverName)
	if err != nil {
		return err
	}
	ss.unmarkSubscriptionDesired(uri)
	callCtx, cancel := approvalwait.WithTimeout(ctx, timeoutFor(ss.cfg, m.callTimeout))
	defer cancel()
	if usesModernProtocol(ss) {
		return m.unsubscribeModern(callCtx, ss, uri)
	}
	_, err = withSessionCall(m, callCtx, ss, "resources/unsubscribe", func(session *sdkmcp.ClientSession) (struct{}, error) {
		return struct{}{}, session.Unsubscribe(callCtx, &sdkmcp.UnsubscribeParams{URI: uri})
	})
	return err
}

func (m *Manager) subscribeModern(ctx context.Context, ss *serverSession, uri string, delay time.Duration) error {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return fmt.Errorf("MCP resource subscription requires a URI")
	}
	if !ss.subscriptionDesired(uri) {
		return nil
	}
	ss.subscriptionsMu.Lock()
	if ss.subscriptions == nil {
		ss.subscriptions = make(map[string]*resourceSubscription)
	}
	if _, ok := ss.subscriptions[uri]; ok {
		ss.subscriptionsMu.Unlock()
		return nil
	}
	ss.subscriptionsMu.Unlock()

	clientOptions := m.subscriptionClientOptions(ss)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "solomon", Version: "dev", Title: "Solomon"}, &clientOptions)
	for _, root := range m.rootsSnapshot() {
		if root != nil {
			client.AddRoots(root)
		}
	}
	stream := followListenStream(client)
	transport, err := m.transportFor(ctx, ss.cfg, m.stderr)
	if err != nil {
		return err
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return err
	}
	if !modernResult(session.InitializeResult()) {
		stream = nil
	}
	err = session.Subscribe(ctx, &sdkmcp.SubscribeParams{URI: uri})
	if err == nil && stream != nil {
		err = stream.waitResource(ctx, uri)
	}
	if err != nil {
		_ = session.Close()
		return err
	}
	if !ss.subscriptionDesired(uri) {
		_ = session.Close()
		return nil
	}

	subscription := &resourceSubscription{client: client, session: session, stream: stream, started: time.Now(), delay: delay}
	ss.subscriptionsMu.Lock()
	if _, ok := ss.subscriptions[uri]; ok {
		ss.subscriptionsMu.Unlock()
		_ = session.Close()
		return nil
	}
	ss.subscriptions[uri] = subscription
	ss.subscriptionsMu.Unlock()
	go m.watchSubscription(ss, uri, subscription)
	return nil
}

func (m *Manager) unsubscribeModern(ctx context.Context, ss *serverSession, uri string) error {
	ss.subscriptionsMu.Lock()
	subscription, ok := ss.subscriptions[uri]
	if ok {
		delete(ss.subscriptions, uri)
	}
	ss.subscriptionsMu.Unlock()
	if !ok {
		return nil
	}

	// Closing the dedicated client cancels its subscriptions/listen stream and
	// leaves the main session's catalog listener untouched. Unsubscribe is
	// still issued first so servers that observe the explicit cancellation can
	// release their resource-side state promptly.
	var errs []error
	if err := subscription.session.Unsubscribe(ctx, &sdkmcp.UnsubscribeParams{URI: uri}); err != nil {
		errs = append(errs, err)
	}
	if err := subscription.session.Close(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *Manager) restoreSubscriptions(ctx context.Context, ss *serverSession) error {
	if m == nil || ss == nil || ss.currentSession() == nil {
		return nil
	}
	uris := ss.desiredSubscriptionURIs()
	if len(uris) == 0 {
		return nil
	}
	if usesModernProtocol(ss) {
		stale := ss.takeSubscriptions()
		var errs []error
		for _, subscription := range stale {
			if subscription != nil && subscription.session != nil {
				if err := subscription.session.Close(); err != nil {
					errs = append(errs, err)
				}
			}
		}
		for _, uri := range uris {
			if !ss.subscriptionDesired(uri) {
				continue
			}
			subscribeCtx, cancel := approvalwait.WithTimeout(ctx, timeoutFor(ss.cfg, m.callTimeout))
			err := m.subscribeModern(subscribeCtx, ss, uri, 0)
			cancel()
			if err != nil {
				errs = append(errs, err)
				go m.recoverSubscription(ss, uri, minRecoveryDelay)
			}
		}
		return errors.Join(errs...)
	}

	session := ss.currentSession()
	var errs []error
	for _, uri := range uris {
		if !ss.subscriptionDesired(uri) || session == nil {
			continue
		}
		subscribeCtx, cancel := approvalwait.WithTimeout(ctx, timeoutFor(ss.cfg, m.callTimeout))
		err := session.Subscribe(subscribeCtx, &sdkmcp.SubscribeParams{URI: uri})
		cancel()
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) watchSubscription(ss *serverSession, uri string, subscription *resourceSubscription) {
	if ss == nil || subscription == nil || subscription.session == nil {
		return
	}
	session := subscription.session
	var err error
	if subscription.stream != nil {
		<-subscription.stream.ended
		err = subscription.stream.err
		_ = session.Close()
	} else {
		err = session.Wait()
	}
	if m == nil || m.closed.Load() {
		return
	}
	if !ss.removeSubscriptionIf(uri, session) {
		return
	}
	params := map[string]any{"server": ss.cfg.Name, "uri": uri}
	if err != nil {
		params["err"] = err.Error()
	}
	logging.Log(logging.WARNING_LOG_LEVEL, "MCP resource subscription lost", logging.LogOptions{Params: params})
	if ss.subscriptionDesired(uri) {
		go m.recoverSubscription(ss, uri, subscription.recoveryDelay())
	}
}

func (s *resourceSubscription) recoveryDelay() time.Duration {
	if time.Since(s.started) >= maxRecoveryDelay {
		return 0
	}
	return nextRecoveryDelay(s.delay)
}

func nextRecoveryDelay(delay time.Duration) time.Duration {
	return min(max(2*delay, minRecoveryDelay), maxRecoveryDelay)
}

func (m *Manager) recoverSubscription(ss *serverSession, uri string, delay time.Duration) {
	if !ss.startRecovery(uri) {
		return
	}
	if !m.runRecovery(ss, uri, delay) {
		ss.abandonRecovery(uri)
	}
}

func (m *Manager) runRecovery(ss *serverSession, uri string, delay time.Duration) bool {
	if delay > 0 && !waitForSessionRecovery(m, delay) {
		return false
	}
	for attempt := 0; ; attempt++ {
		if m == nil || m.closed.Load() || !ss.subscriptionDesired(uri) {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeoutFor(ss.cfg, m.callTimeout))
		err := func() error {
			if _, err := m.ensureSession(ctx, ss); err != nil {
				return err
			}
			return m.subscribeModern(ctx, ss, uri, delay)
		}()
		cancel()
		if err == nil && ss.finishRecovery(uri) {
			return true
		}
		if err != nil && attempt%5 == 0 {
			logging.Log(logging.WARNING_LOG_LEVEL, "MCP resource subscription recovery failed", logging.LogOptions{Params: map[string]any{"server": ss.cfg.Name, "uri": uri, "err": err.Error()}})
		}
		delay = nextRecoveryDelay(delay)
		if !waitForSessionRecovery(m, delay) {
			return false
		}
	}
}

func waitForSessionRecovery(m *Manager, delay time.Duration) bool {
	if m == nil {
		return false
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return !m.closed.Load()
	case <-m.done:
		return false
	}
}
