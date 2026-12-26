package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/speech"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

func TestVideoMessageCarriesPathAndSpeech(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	for name, native := range map[string]bool{"file": true, "sheets": false} {
		var bodies []string
		backend := videoBackend(t.Name()+name, &bodies, false)
		if !native {
			backend.VideoInput = nil
		}
		path := filepath.Join(t.TempDir(), "clip.mp4")
		copyVideoFixture(t, "speech.mp4", path)
		files := map[int]string{0: path}
		req := llm.TurnRequest{Model: name, ImageFiles: files, Messages: []chatstore.Message{{Role: "user", Content: images.CanonicalizeUserLineForStorage("what is said in [img-0]?", files)}}}
		video.StartTranscript(path)
		if _, err := video.Transcribe(context.Background(), path, 0, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := backend.StreamTurn(context.Background(), req, io.Discard, llm.StreamOpts{}); err != nil {
			t.Fatal(err)
		}
		wirePath, err := json.Marshal(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(bodies) != 1 || strings.Contains(bodies[0], "video_url") != native || !strings.Contains(bodies[0], strings.Trim(string(wirePath), `"`)) || !strings.Contains(bodies[0], "transcribed automatically") {
			t.Fatalf("%s: path or transcript missing", name)
		}
	}
	silent := filepath.Join(t.TempDir(), "silent.mp4")
	data, err := os.ReadFile(videoFixture("h264.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(silent, bytes.ReplaceAll(data, []byte("soun"), []byte("hint")), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := video.Probe(silent); err != nil || info.Audio != "" {
		t.Fatalf("silent fixture: %+v, %v", info, err)
	}
	if err := video.AwaitTranscript(context.Background(), silent, nil); err != nil {
		t.Fatal(err)
	}
	if text := video.DescribeTranscript(silent); text != "It has no audio." {
		t.Fatalf("video without audio: %q", text)
	}
}

type renderingBackend struct {
	*turnScriptBackend
	messages []string
}

func (b *renderingBackend) StreamTurn(ctx context.Context, req llm.TurnRequest, out io.Writer, opts llm.StreamOpts) (llm.AssistantTurnResult, error) {
	var text strings.Builder
	for _, segment := range images.ParseUserMediaSegments(req.Messages[0].Content, req.ImageFiles, nil) {
		text.WriteString(segment.Text + segment.ImagePath)
	}
	b.messages = append(b.messages, text.String())
	return b.turnScriptBackend.StreamTurn(ctx, req, out, opts)
}

func attachedVideoRuntime(t *testing.T) (*agentruntime.Runtime, *renderingBackend) {
	backend := &renderingBackend{turnScriptBackend: &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{{Content: "seen"}}}}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		dir, err := paths.ChatImagesDir(testProjectHex)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, r.Session.ID+".0.mp4")
		copyVideoFixture(t, "speech.mp4", path)
		r.Session.ImageFiles = map[int]string{0: path}
		r.Session.Messages[0].Content = images.CanonicalizeUserLineForStorage("what is said in [img-0]?", r.Session.ImageFiles)
	})
	return rt, backend
}

func TestFirstRequestHasFramesAndSpeech(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	rt, backend := attachedVideoRuntime(t)
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(backend.messages) != 1 || !strings.Contains(backend.messages[0], "transcribed automatically") || !strings.Contains(backend.messages[0], ".frames") {
		t.Fatalf("requests: %q", backend.messages)
	}
}

func TestStoppedTurnDoesNotWaitForSpeech(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	rt, backend := attachedVideoRuntime(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = rt.RunAgentTurnsForTest(ctx)
	if len(backend.messages) != 0 {
		t.Fatal("a request was sent")
	}
	path := rt.Session.ImageFiles[0]
	if err := video.AwaitTranscript(ctx, path, cancel); !errors.Is(err, context.Canceled) {
		t.Fatalf("wait: %v", err)
	}
	if err := video.AwaitTranscript(context.Background(), path, nil); err != nil || !strings.Contains(video.DescribeTranscript(path), "transcribed automatically") {
		t.Fatalf("the transcription did not go on: %v", err)
	}
}

func TestSpeechFollowsRenamedChat(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	rt, _ := attachedVideoRuntime(t)
	old := rt.Session.ImageFiles[0]
	renamed := false
	err := video.AwaitTranscript(context.Background(), old, func() {
		renamed = true
		if err := chatstore.MigrateImagePathsAfterChatRename(testProjectHex, rt.Session, rt.Session.ID, "renamed"); err != nil {
			t.Error(err)
		}
	})
	path := rt.Session.ImageFiles[0]
	if err != nil || !renamed || path == old {
		t.Fatalf("renamed %v, %s, %v", renamed, path, err)
	}
	if _, err := os.Stat(path + ".speech.json"); err != nil || !strings.Contains(video.DescribeTranscript(path), "transcribed automatically") {
		t.Fatalf("transcript of the renamed video: %v", err)
	}
}

func TestAgentTranscribesAttachedVideo(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	path := filepath.Join(t.TempDir(), "clip.mp4")
	copyVideoFixture(t, "speech.mp4", path)
	source := fmt.Sprintf(`package main
import ("fmt"; "sdk")
func main() {
 text, err := sdk.TranscribeVideo(%q, 0, 0, "listen")
 if err != nil { panic(err) }
 if _, err := sdk.ReadVideo(%q, 0, 2, "look"); err != nil { panic(err) }
 fmt.Println("heard: " + text)
}`, path, path)
	args, _ := json.Marshal(map[string]string{"source": source, "intent": "listen"})
	run := func() string {
		backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
			{ToolCalls: []llm.AssistantToolCall{{ID: "speech", Name: "orchestrate", Arguments: string(args)}}},
			{Content: "heard"},
		}}
		rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
			r.Session.ImageFiles = map[int]string{0: path}
		})
		if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, message := range rt.Session.Messages {
			if message.Role == "tool" {
				return message.Content
			}
		}
		return ""
	}
	if result := run(); !strings.Contains(result, "transcribed automatically") {
		t.Fatalf("attached video: %s", result)
	}
}

func TestVideoWithoutSpeechModelStillHasFrames(t *testing.T) {
	var bodies []string
	backend := videoBackend(t.Name(), &bodies, false)
	backend.VideoInput = nil
	req := videoTurn(t, "no-model")
	video.StartTranscript(req.ImageFiles[0])
	if _, err := video.Transcribe(context.Background(), req.ImageFiles[0], 0, 0); err == nil {
		t.Fatal("transcribed without a model")
	}
	if _, err := backend.StreamTurn(context.Background(), req, io.Discard, llm.StreamOpts{}); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 || strings.Count(bodies[0], "data:image/jpeg;base64,") != 2 || !strings.Contains(bodies[0], "could not be transcribed") {
		t.Fatal("frames or the transcript note are missing")
	}
}
