package llm

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/transport"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	openai "github.com/openai/openai-go/v2"
)

type ErrorClass int

const (
	ErrorPermanent ErrorClass = iota
	ErrorRetryable
	ErrorCircuitOpen
)

var errEmptyTurn = errors.New("the provider returned an empty answer")

type outputSentError struct{ error }

func (e outputSentError) Unwrap() error { return e.error }

func ClassifyAPIError(err error, circuitOpen bool) (ErrorClass, int, time.Duration) {
	if circuitOpen || errors.Is(err, ErrCircuitOpen) {
		return ErrorCircuitOpen, 0, 0
	}
	if err == nil {
		return ErrorPermanent, 0, 0
	}
	var sent outputSentError
	if errors.Is(err, ErrStreamAccumulatorRejected) || errors.As(err, &sent) {
		return ErrorPermanent, 0, 0
	}
	var cursorErr *cursorauth.AgentResponseError
	if errors.As(err, &cursorErr) {
		if cursorErr.Retryable || retryableStatus(cursorErr.StatusCode) {
			return ErrorRetryable, cursorErr.StatusCode, 0
		}
		return ErrorPermanent, cursorErr.StatusCode, 0
	}
	var phe *transport.ProviderHTTPError
	if errors.As(err, &phe) {
		if retryableStatus(phe.StatusCode) {
			return ErrorRetryable, phe.StatusCode, phe.RetryAfter
		}
		return ErrorPermanent, phe.StatusCode, 0
	}
	var streamErr *transport.StreamError
	if errors.As(err, &streamErr) {
		if streamErr.Permanent {
			return ErrorPermanent, streamErr.StatusCode, 0
		}
		return ErrorRetryable, streamErr.StatusCode, 0
	}
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		if retryableStatus(apiErr.StatusCode) && !transport.PermanentKind(apiErr.Type) && !transport.PermanentKind(apiErr.Code) {
			return ErrorRetryable, apiErr.StatusCode, transport.ParseRetryAfterHeader(apiErr.Response)
		}
		return ErrorPermanent, apiErr.StatusCode, 0
	}
	if errors.Is(err, errEmptyTurn) || slowFailure(err) || errors.Is(err, networkhttp.ErrRouteChanged) {
		return ErrorRetryable, 0, 0
	}
	if code := statusCodeFromMessage(err.Error()); code > 0 {
		if retryableStatus(code) {
			return ErrorRetryable, code, 0
		}
		return ErrorPermanent, code, 0
	}
	if isRetryableNetErr(err) {
		return ErrorRetryable, 0, 0
	}
	return ErrorPermanent, 0, 0
}

func retryableStatus(code int) bool { return transport.RetryableStatus(code) }

func slowFailure(err error) bool {
	var networkErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkErr) && networkErr.Timeout())
}

func WaitingForNetwork(err error) bool {
	var diagnosed *networkhealth.Error
	return errors.As(err, &diagnosed) && diagnosed.Diagnosis.Cause == networkhealth.Offline
}

var retryableNetworkTexts = []string{
	"connection reset",
	"connection refused",
	"connection aborted",
	"connection timed out",
	"connection attempt failed",
	"connected host has failed to respond",
	"forcibly closed",
	"actively refused",
	"use of closed network connection",
	"closed pipe",
	"broken pipe",
	"eof",
	"timeout",
	"no such host",
	"server misbehaving",
	"network is unreachable",
	"network is down",
	"unreachable network",
	"unreachable host",
	"no route to host",
	"host is down",
	"transport connection broken",
	"server closed idle connection",
	"client connection lost",
	"client connection force closed",
	"goaway",
	"stream error",
	"stream ended before",
	"claude connection error",
}

func isRetryableNetErr(err error) bool {
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, sub := range retryableNetworkTexts {
		if strings.Contains(msg, sub) {
			return true
		}
	}
	return false
}

var (
	labelledStatusRe = regexp.MustCompile(`(?i)\b(?:http|status|status[ _]code|error[ _]code|code|error)\b["']?[ :=(]{1,3}([45]\d\d)\b`)
	statusLineRe     = regexp.MustCompile(`(?:^|: ?|\()([45]\d\d)(?:$|[:)]| *\{| [A-Z][A-Za-z']+)`)
)

func statusCodeFromMessage(msg string) int {
	before, _, _ := strings.Cut(msg, "{")
	for _, search := range []struct {
		pattern *regexp.Regexp
		text    string
	}{{labelledStatusRe, before}, {statusLineRe, before}, {labelledStatusRe, msg}} {
		if match := search.pattern.FindStringSubmatch(search.text); match != nil {
			code, _ := strconv.Atoi(match[1])
			return code
		}
	}
	return 0
}

func localHost(hostKey string) bool {
	address, err := url.Parse("//" + hostKey)
	if err != nil {
		return false
	}
	if ip, err := netip.ParseAddr(address.Hostname()); err == nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	return config.IsLocalEndpoint("http://" + hostKey)
}

func localServerDown(err error, hostKey string) bool {
	var dial *net.OpError
	return errors.As(err, &dial) && dial.Op == "dial" && localHost(hostKey)
}

func emptyTurn(turn AssistantTurnResult) bool {
	if strings.TrimSpace(turn.Content) != "" || len(turn.ToolCalls) > 0 || strings.TrimSpace(turn.ProxyToolCorrection) != "" {
		return false
	}
	return turn.FinishReason == "" || strings.EqualFold(strings.TrimSpace(turn.FinishReason), FinishReasonStop)
}
