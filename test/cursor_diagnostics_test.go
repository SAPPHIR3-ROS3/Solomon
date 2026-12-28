package test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

func TestCursorAgentTrailerDiagnostics(t *testing.T) {
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"X-Request-Id": {"req-503"}}}
	wire := []byte{8, 5, 18, 19, 10, 4, 'B', 'u', 's', 'y', 18, 9, 't', 'r', 'y', ' ', 'a', 'g', 'a', 'i', 'n', 32, 1}
	for _, tc := range []struct {
		name, detail string
		want         []string
		class        llm.ErrorClass
	}{
		{
			name:   "protobuf",
			detail: fmt.Sprintf(`"value":%q`, base64.StdEncoding.EncodeToString(wire)),
			want:   []string{`cursor_error="5"`, `cursor_title="Busy"`, `cursor_detail="try again"`, "cursor_retryable=true"},
			class:  llm.ErrorRetryable,
		},
		{
			name:   "JSON",
			detail: `"debug":{"error":"BAD_MODEL_NAME","details":{"title":"Model unavailable","detail":"Bearer test-credential","isRetryable":false}}`,
			want:   []string{`cursor_error="BAD_MODEL_NAME"`, `cursor_title="Model unavailable"`, `cursor_detail="Bearer <secret>"`, "cursor_retryable=false"},
			class:  llm.ErrorPermanent,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := fmt.Sprintf(`{"error":{"code":"unavailable","message":"Error","details":[{"type":"aiserver.v1.ErrorDetails",%s}]}}`, tc.detail)
			err := cursor.AgentTrailerErrorForTest([]byte(payload), resp, "grok-4.7", "agent.example", "cli-test")
			if err == nil {
				t.Fatal("expected Connect error")
			}
			for _, part := range append(tc.want, `connect_code="unavailable"`, `model="grok-4.7"`, `host="agent.example"`, `client="cli-test"`, "http_status=200", `request_id="req-503"`) {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("missing %q in %s", part, err)
				}
			}
			if class, status, _ := llm.ClassifyAPIError(err, false); class != tc.class || status != http.StatusOK {
				t.Errorf("classification: class=%v status=%d", class, status)
			}
		})
	}
	if err := cursor.AgentTrailerErrorForTest([]byte(` {"metadata":{}}`), resp, "", "", ""); err != nil {
		t.Fatalf("successful trailer: %v", err)
	}
	if err := cursor.AgentTrailerErrorForTest([]byte(`{"error":`), resp, "", "", ""); err == nil || !strings.Contains(err.Error(), "invalid Connect trailer") {
		t.Fatalf("malformed trailer: %v", err)
	}
}
