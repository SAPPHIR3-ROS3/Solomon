package test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"

	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func stopCursorSidecar(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		cursorint.DefaultManager().Stop()
	})
}

func forceColor(t *testing.T, out io.Writer) {
	t.Helper()
	termcolor.Init(termcolor.InitOptions{Out: out, ForceColor: true})
	t.Cleanup(func() { termcolor.Init(termcolor.InitOptions{Out: io.Discard, NoColor: true}) })
}

func testDeps(sess *chatstore.Session) commands.Deps {
	if sess == nil {
		sess = &chatstore.Session{}
	}
	thresh := config.DefaultCompactionThresholdTokens
	var shellFirst bool
	return commands.Deps{
		Ctx:   context.Background(),
		Out:   io.Discard,
		Stdin: strings.NewReader(""),
		Cfg: func() *config.Root {
			p := &config.Provider{Name: "p", BaseURL: "http://127.0.0.1:9", APIKey: "k"}
			return &config.Root{Current: config.Current{Provider: "p", Model: "m"}, Providers: map[string]*config.Provider{"p": p}}
		}(),
		SaveCfg:  func() error { return nil },
		ProjHex:  "0000000000000000000000000000000000000000000000000000000000000000",
		ProjRoot: "/tmp/solomon-test-proj",
		Session: func() *chatstore.Session {
			return sess
		},
		SetSession: func(s *chatstore.Session) { *sess = *s },

		MutateSession: func(fn func(*chatstore.Session)) { fn(sess) },

		SetMode: func(string) {},
		GetMode: func() string { return "agent" },

		ApplyCurrentModel: func(_, _ string) error { return nil },
		Model:             func() string { return "m" },
		Provider: func() *config.Provider {
			return &config.Provider{Name: "p", BaseURL: "http://127.0.0.1:9", APIKey: "k"}
		},
		CompactionThresholdTokens:    func() int64 { return thresh },
		SetCompactionThresholdTokens: func(n int64) { thresh = n },
		Client:                       openai.NewClient(option.WithAPIKey("x"), option.WithBaseURL("http://127.0.0.1:9/")),
		CheckpointGoto:               func(*checkpoint.FullCheckpointID) error { return nil },
		CheckpointRewind:             func(*checkpoint.RewindPlan) error { return nil },

		GetReplShellFirst: func() bool { return shellFirst },
		SetReplShellFirst: func(v bool) { shellFirst = v },
	}
}

func execDeferredToolForTest(env *agenttools.Env, inv tooling.Invocation) (any, error) {
	if env == nil {
		env = &agenttools.Env{}
	}
	env.AllowDeferredTools = true
	return agenttools.Exec(context.Background(), env, "agent", inv)
}
