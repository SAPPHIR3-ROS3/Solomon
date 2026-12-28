package transport

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// StreamError reports an answer that started with HTTP 200 but cannot be used.
type StreamError struct {
	Message    string
	StatusCode int
	Permanent  bool
	Err        error
}

func (e *StreamError) Error() string { return e.Message }

func (e *StreamError) Unwrap() error { return e.Err }

func RetryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooEarly, http.StatusTooManyRequests:
		return true
	case http.StatusNotImplemented, http.StatusHTTPVersionNotSupported:
		return false
	}
	return code >= 500 && code <= 599
}

func PermanentKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "invalid_request_error", "invalid_request", "invalid_prompt", "invalid_api_key",
		"authentication_error", "permission_error", "permission_denied", "not_found_error",
		"model_not_found", "unsupported_model", "context_length_exceeded", "request_too_large",
		"insufficient_quota", "billing_error", "billing_not_active", "usage_limit_reached",
		"content_filter", "content_policy_violation":
		return true
	}
	return false
}

// NewPayloadError classifies an error object sent in place of, or inside, a stream.
func NewPayloadError(message, payload string) *StreamError {
	failure := &StreamError{Message: message}
	var body struct {
		Type   string `json:"type"`
		Code   any    `json:"code"`
		Status any    `json:"status"`
	}
	if json.Unmarshal([]byte(payload), &body) != nil {
		return failure
	}
	for _, value := range []any{body.Code, body.Status} {
		switch value := value.(type) {
		case float64:
			if value >= 400 && value <= 599 {
				failure.StatusCode = int(value)
			}
		case string:
			if code, err := strconv.Atoi(value); err == nil && code >= 400 && code <= 599 {
				failure.StatusCode = code
			}
			failure.Permanent = failure.Permanent || PermanentKind(value)
		}
	}
	failure.Permanent = failure.Permanent || PermanentKind(body.Type) || (failure.StatusCode > 0 && !RetryableStatus(failure.StatusCode))
	return failure
}
