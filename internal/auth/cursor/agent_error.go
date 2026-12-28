package cursor

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type AgentResponseError struct {
	StatusCode int
	Retryable  bool
	message    string
}

func (e *AgentResponseError) Error() string { return e.message }

type agentErrorDetail struct {
	Type  string          `json:"type"`
	Value string          `json:"value"`
	Debug json.RawMessage `json:"debug"`
}

type agentProviderError struct {
	Code    json.RawMessage `json:"error"`
	Details struct {
		Title     string `json:"title"`
		Detail    string `json:"detail"`
		Retryable *bool  `json:"isRetryable"`
	} `json:"details"`
}

func (s *AgentSession) responseContext(resp *http.Response, client string, metadata http.Header) string {
	context := fmt.Sprintf("model=%q host=%q client=%q http_status=%d", s.sentModel, s.host, client, resp.StatusCode)
	id := firstNonEmpty(resp.Header.Get("X-Request-Id"), resp.Header.Get("X-Cursor-Request-Id"), resp.Trailer.Get("X-Request-Id"), resp.Trailer.Get("X-Cursor-Request-Id"))
	for key, values := range metadata {
		if id == "" && len(values) > 0 && (strings.EqualFold(key, "x-request-id") || strings.EqualFold(key, "x-cursor-request-id")) {
			id = values[0]
		}
	}
	if id == "" && resp.Request != nil {
		id = resp.Request.Header.Get("X-Request-Id")
	}
	if id != "" {
		context += fmt.Sprintf(" request_id=%q", cursorDiagnosticText(id))
	}
	return context
}

func (s *AgentSession) trailerError(payload []byte, resp *http.Response, client string) error {
	var trailer struct {
		Metadata http.Header `json:"metadata"`
		Error    *struct {
			Code    string             `json:"code"`
			Message string             `json:"message"`
			Details []agentErrorDetail `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(payload, &trailer); err != nil || !strings.HasPrefix(strings.TrimSpace(string(payload)), "{") {
		return &AgentResponseError{StatusCode: resp.StatusCode, message: fmt.Sprintf("Cursor Agent invalid Connect trailer (%s)", s.responseContext(resp, client, nil))}
	}
	if trailer.Error == nil {
		return nil
	}
	failure := trailer.Error
	retryable := failure.Code == "unavailable" || failure.Code == "aborted" || failure.Code == "deadline_exceeded" || failure.Code == "internal"
	diagnostic := fmt.Sprintf("Cursor Agent Connect error (%s connect_code=%q): %s", s.responseContext(resp, client, trailer.Metadata), cursorDiagnosticText(failure.Code), cursorDiagnosticText(failure.Message))
	for i, detail := range failure.Details {
		if i >= 8 {
			diagnostic += fmt.Sprintf(" omitted_details=%d", len(failure.Details)-i)
			break
		}
		diagnostic += fmt.Sprintf(" detail_type=%q", cursorDiagnosticText(detail.Type))
		if detail.Type != "aiserver.v1.ErrorDetails" {
			continue
		}
		provider := detail.providerError()
		var code string
		if err := json.Unmarshal(provider.Code, &code); err != nil {
			var number json.Number
			if json.Unmarshal(provider.Code, &number) == nil {
				code = number.String()
			}
		}
		if code != "" {
			diagnostic += fmt.Sprintf(" cursor_error=%q", cursorDiagnosticText(code))
		}
		if provider.Details.Title != "" {
			diagnostic += fmt.Sprintf(" cursor_title=%q", cursorDiagnosticText(provider.Details.Title))
		}
		if provider.Details.Detail != "" {
			diagnostic += fmt.Sprintf(" cursor_detail=%q", cursorDiagnosticText(provider.Details.Detail))
		}
		if provider.Details.Retryable != nil {
			retryable = *provider.Details.Retryable
			diagnostic += fmt.Sprintf(" cursor_retryable=%t", retryable)
		}
	}
	return &AgentResponseError{StatusCode: resp.StatusCode, Retryable: retryable, message: diagnostic}
}

func (d agentErrorDetail) providerError() agentProviderError {
	var provider agentProviderError
	wire, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(d.Value, "="))
	if err == nil {
		fields, err := agentWireFields(wire)
		if err == nil {
			if code := agentWireVarint(fields, 1); code != 0 {
				provider.Code = json.RawMessage(fmt.Sprint(code))
			}
			custom, err := agentWireFields(agentWireBytes(fields, 2))
			if err == nil {
				provider.Details.Title = string(agentWireBytes(custom, 1))
				provider.Details.Detail = string(agentWireBytes(custom, 2))
				for _, field := range custom {
					if field.number == 4 && field.wire == 0 {
						retryable := field.value != 0
						provider.Details.Retryable = &retryable
					}
				}
			}
		}
	}
	if len(d.Debug) != 0 {
		_ = json.Unmarshal(d.Debug, &provider)
	}
	return provider
}

func cursorDiagnosticText(value string) string {
	return clipChatBody([]byte(logging.RedactReport(value)))
}

func AgentTrailerErrorForTest(payload []byte, resp *http.Response, model, host, client string) error {
	session := AgentSession{sentModel: model, host: host}
	return session.trailerError(payload, resp, client)
}
