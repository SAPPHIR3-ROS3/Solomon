package test

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *lockedBuffer) contains(part []byte) bool {
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		b.mu.Lock()
		found := bytes.Contains(b.data.Bytes(), part)
		b.mu.Unlock()
		if found || time.Now().After(deadline) {
			return found
		}
	}
}

func cursorImageOutcome(result []byte) cursorauth.AgentEvent {
	tool := pbBytes(28, append(pbBytes(1, pbString(1, "a fox")), pbBytes(2, result)...))
	update := pbBytes(3, append(pbString(1, "call"), pbBytes(2, tool)...))
	return cursorauth.DecodeAgentServerMessage(pbBytes(1, append(update, pbVarint(25, 1700000000000)...)))
}

func cursorFileRequest(field int, args []byte) cursorauth.AgentEvent {
	exec := append(pbVarint(1, 5), pbBytes(field, args)...)
	return cursorauth.DecodeAgentServerMessage(pbBytes(2, append(exec, pbString(15, "exec-5")...)))
}

func TestCursorAgentEventsIgnoreTrailingTimestamp(t *testing.T) {
	update := append(pbBytes(1, pbString(1, "hello")), pbVarint(25, 1700000000000)...)
	if got := cursorauth.DecodeAgentServerMessage(pbBytes(1, update)); got.Text != "hello" {
		t.Fatalf("event = %+v", got)
	}
}

func TestCursorImageToolReturnsWrittenImage(t *testing.T) {
	picture := testPNG(t)
	reference := cursorauth.AgentImage{Data: append(testPNG(t), "reference"...), Filename: "Photo.PNG"}
	query := pbBytes(1, pbString(1, "a fox"))
	sent := &lockedBuffer{}
	session := cursorauth.AgentSessionForTest([]cursorauth.AgentEvent{
		{Context: &cursorauth.AgentExecRequest{ID: 1, ExecID: "exec-1"}},
		cursorauth.DecodeAgentServerMessage(pbBytes(7, append(pbVarint(1, 2), pbBytes(12, query)...))),
		cursorFileRequest(7, pbString(1, "/etc/passwd")),
		cursorFileRequest(7, pbString(1, "/workspace/reference-1.png")),
		cursorFileRequest(3, append(pbString(1, "/workspace/fox.png"), pbBytes(5, picture)...)),
	}, sent)
	defer session.Close()

	got, err := session.ReceiveImage(context.Background(), []cursorauth.AgentImage{reference})
	if err != nil || !bytes.Equal(got, picture) {
		t.Fatalf("image mismatch, err %v", err)
	}
	if !sent.contains([]byte("/workspace")) || !sent.contains(pbBytes(12, pbBytes(1, pbString(1, "a fox")))) {
		t.Fatal("the workspace and the approval must be sent")
	}
	if !sent.contains(pbBytes(5, reference.Data)) || !sent.contains([]byte("unavailable in Solomon")) {
		t.Fatal("only the reference may be served")
	}
}

func TestCursorImageToolReadsInlineImageAndReportsFailures(t *testing.T) {
	picture := testPNG(t)
	inline := pbBytes(1, pbString(2, base64.StdEncoding.EncodeToString(picture)))
	failed := pbBytes(2, pbString(1, "content blocked"))
	ended := cursorauth.AgentEvent{Ended: true}
	for _, tc := range []struct {
		name   string
		events []cursorauth.AgentEvent
		want   string
	}{
		{"inline", []cursorauth.AgentEvent{cursorImageOutcome(inline)}, ""},
		{"tool error", []cursorauth.AgentEvent{cursorImageOutcome(failed), {Text: "sorry"}, ended}, "content blocked"},
		{"refusal", []cursorauth.AgentEvent{{Text: "I cannot "}, {Text: "draw this"}, ended}, "I cannot draw this"},
		{"cut stream", nil, "ended without an image"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := cursorauth.AgentSessionForTest(tc.events, &lockedBuffer{})
			defer session.Close()
			got, err := session.ReceiveImage(context.Background(), nil)
			if tc.want == "" {
				if err != nil || !bytes.Equal(got, picture) {
					t.Fatalf("image mismatch, err %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCursorImagePromptAndRatios(t *testing.T) {
	prompt := cursorauth.ImagePrompt("Una volpe rossa seduta\nsenza testo", "16:9", []cursorauth.AgentImage{{Filename: "a.JPG"}, {Filename: "b"}})
	for _, want := range []string{"<description>\nUna volpe rossa seduta\nsenza testo\n</description>", "Aspect ratio: 16:9", "/workspace/reference-1.jpg", "/workspace/reference-2.png"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt misses %q:\n%s", want, prompt)
		}
	}
	if short := cursorauth.ImagePrompt("A fox", "", nil); !strings.Contains(short, "<description>\nCreate an image of the following subject: A fox\n</description>") {
		t.Errorf("short descriptions need an introduction:\n%s", short)
	}
	for raw, want := range map[string]string{"": "", "1:1": "1:1", "21:9": "16:9", "2:1": "16:9", "3:2": "4:3", "4:5": "3:4", "9:21": "9:16"} {
		aspect, err := imagegen.ParseAspect(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := aspect.CursorRatio(); got != want {
			t.Errorf("ratio for %q = %q, want %q", raw, got, want)
		}
	}
}

func TestCursorSubCatalogListsImageModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"composer-2.5","supportsAgent":true}]}`))
	}))
	defer srv.Close()
	defer cursorauth.SetModelsEndpointForTest(srv.URL)()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	p := &config.Provider{Name: config.ProviderNameCursorSub, AuthKind: config.AuthKindOAuthCursor, OAuthAccessToken: "access", OAuthRefreshToken: "refresh", OAuthExpiresAt: "2099-01-01T00:00:00Z"}
	ids, err := connect.ListModelsForProviderAll(context.Background(), config.EmptyRoot(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"composer-2.5", imagegen.CursorModel}) {
		t.Fatalf("ids = %v", ids)
	}
	if !imagegen.IsImageModel(context.Background(), p, imagegen.CursorModel) {
		t.Fatal("the Cursor image entry must be an image model")
	}
}
