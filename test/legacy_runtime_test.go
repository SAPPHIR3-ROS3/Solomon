package test

import (
	"errors"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestResolveTurnInvocations_nativePreferredWhenOptional(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{Tools: config.Tools{Legacy: true}},
	}
	turn := llm.AssistantTurnResult{
		ToolCalls: []llm.AssistantToolCall{{ID: "c1", Name: "shell", Arguments: `{"command":"go test","intent":"run tests"}`}},
		Content:   `<tool_calls><tool name="readFile"><args>{"path":"x"}</args></tool></tool_calls>`,
	}
	invs, ids, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || malformed != nil {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
	if len(invs) != 1 || invs[0].Name != "shell" || ids[0] != "c1" {
		t.Fatalf("invs=%+v ids=%v", invs, ids)
	}
}

func TestResolveTurnInvocations_cursorProviderUsesNativeWithoutForce(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{},
		Prov: &config.Provider{Name: config.ProviderNameCursorAPI, AuthKind: config.AuthKindCursorAPI},
	}
	turn := llm.AssistantTurnResult{
		ToolCalls: []llm.AssistantToolCall{{ID: "c1", Name: "shell", Arguments: `{"command":"go test","intent":"run tests"}`}},
	}
	invs, ids, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || malformed != nil {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
	if len(invs) != 1 || invs[0].Name != "shell" || ids[0] != "c1" {
		t.Fatalf("invs=%+v ids=%v", invs, ids)
	}
}

func TestResolveTurnInvocations_nonCursorCleanConfigUsesNative(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{},
		Prov: &config.Provider{Name: "openai", AuthKind: config.AuthKindAPIKey},
	}
	turn := llm.AssistantTurnResult{
		ToolCalls: []llm.AssistantToolCall{{ID: "c1", Name: "shell", Arguments: `{"command":"go test","intent":"run tests"}`}},
	}
	invs, ids, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || malformed != nil || len(invs) != 1 || ids[0] != "c1" {
		t.Fatalf("reject=%v malformed=%v invs=%+v ids=%v", reject, malformed, invs, ids)
	}
}

func TestResolveTurnInvocations_forceRejectsNative(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{Tools: config.Tools{Legacy: true, LegacyForce: true}},
	}
	turn := llm.AssistantTurnResult{
		ToolCalls: []llm.AssistantToolCall{{ID: "c1", Name: "shell", Arguments: `{}`}},
	}
	_, _, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if !reject || malformed != nil {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
}

func TestResolveTurnInvocations_legacyXML(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{Tools: config.Tools{Legacy: true, LegacyForce: true}},
	}
	block := `<tool_calls><tool name="stat"><intent>inspect module</intent><args>{"path":"go.mod"}</args></tool></tool_calls>`
	turn := llm.AssistantTurnResult{Content: block}
	invs, ids, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || malformed != nil {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
	if len(invs) != 1 || invs[0].Name != "stat" || ids[0] != "" {
		t.Fatalf("invs=%+v ids=%v", invs, ids)
	}
	if string(invs[0].Args) != `{"intent":"inspect module","path":"go.mod"}` {
		t.Fatalf("args=%s", invs[0].Args)
	}
}

func TestLegacyXMLDeferredAvailability(t *testing.T) {
	r := &agentruntime.Runtime{Mode: "agent", Cfg: &config.Root{Tools: config.Tools{Legacy: true}}}
	for _, name := range []string{"createDir", "httpRequest", "stat", "copyFile", "fileLock", "shell", "cloakBrowser", "parallel", "shared", "buildPlan"} {
		turn := llm.AssistantTurnResult{Content: `<tool_calls><tool name="` + name + `"><intent>test availability</intent><args>{}</args></tool></tool_calls>`}
		invs, _, _, err := r.ResolveTurnInvocations(turn, nil)
		switch name {
		case "shell", "cloakBrowser", "parallel", "shared", "buildPlan":
			if !errors.Is(err, tooling.ErrUnknownLegacyTool) {
				t.Errorf("agent %s: %v", name, err)
			}
		default:
			if err != nil || len(invs) != 1 || !invs[0].LegacyDeferred {
				t.Errorf("agent %s: %v, %v", name, invs, err)
			}
		}
		r.Mode = "chat"
		if _, _, _, err := r.ResolveTurnInvocations(turn, nil); !errors.Is(err, tooling.ErrUnknownLegacyTool) {
			t.Errorf("chat %s: %v", name, err)
		}
		r.Mode = "agent"
	}
}

func TestResolveTurnInvocations_unknownToolName(t *testing.T) {
	r := &agentruntime.Runtime{
		Mode: "agent",
		Cfg:  &config.Root{Tools: config.Tools{Legacy: true, LegacyForce: true}},
	}
	block := `<tool_calls><tool name="notRegistered"><intent>validate tool name</intent><args>{}</args></tool></tool_calls>`
	turn := llm.AssistantTurnResult{Content: block}
	_, _, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || !errors.Is(malformed, tooling.ErrUnknownLegacyTool) {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
}

func TestRenderAgent_externalToolBridgeOmitsLegacyForceBlock(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	if err := prompt.EnsureTemplatesInstalled(); err != nil {
		t.Fatal(err)
	}
	got, err := prompt.RenderAgent(prompt.Data{
		Tools:              "name: orchestrate",
		Syntax:             prompt.ExternalToolBridgeInvocationSyntax(),
		ExternalToolBridge: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "Legacy text tools force is ON") {
		t.Fatalf("bridge prompt must not include legacy_force section: %q", got)
	}
	if strings.Contains(got, `name="readFile"`) || strings.Contains(got, `name="shell"`) || strings.Contains(got, `<tool name=`) {
		t.Fatalf("bridge prompt must not include deferred-tool XML examples: %q", got)
	}
	if !strings.Contains(got, "native API tool_calls") || !strings.Contains(got, "orchestrate") {
		t.Fatalf("bridge prompt must describe native API tool_calls with orchestrate: %q", got)
	}
	if !strings.Contains(strings.ToLower(got), "do not write <tool_calls> xml") {
		t.Fatalf("bridge prompt must forbid XML tool blocks: %q", got)
	}
	for _, tool := range []string{"orchestrate", "searchTools", "subagent", "switchMode", "searchSkill", "loadSkill"} {
		if !strings.Contains(got, tool) {
			t.Fatalf("bridge prompt must describe native tool %q in ExternalToolBridge clause: %q", tool, got)
		}
	}
	if !strings.Contains(got, "blocked by the sidecar") || !strings.Contains(got, "orchestrate SDK use only") {
		t.Fatalf("bridge prompt must block Cursor built-ins and deferred direct calls: %q", got)
	}
	if strings.Contains(got, "[Harness]") || strings.Contains(got, "host harness") {
		t.Fatalf("bridge prompt must not reference external transport: %q", got)
	}
	if !strings.Contains(got, "## Available tools") {
		t.Fatalf("want tool dump: %q", got)
	}
	if !strings.Contains(got, "AGENT mode") {
		t.Fatalf("want agent mode prompt: %q", got)
	}
}

func TestExternalToolBridgeInvocationSyntax(t *testing.T) {
	got := prompt.ExternalToolBridgeInvocationSyntax()
	for _, want := range []string{"native API tool_calls", "orchestrate", "searchTools", "subagent", "switchMode", "searchSkill", "loadSkill"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in bridge syntax: %q", want, got)
		}
	}
	for _, omit := range []string{`<tool name=`, `<tool_calls>\n<tool`, `name="readFile"`, `name="editFile"`, `name="shell"`, "Legacy text tools"} {
		if strings.Contains(got, omit) {
			t.Fatalf("bridge syntax must not include %q: %q", omit, got)
		}
	}
}

func TestResolveTurnInvocations_externalToolBridgeIgnoresLegacyXML(t *testing.T) {
	r := &agentruntime.Runtime{
		Prov: &config.Provider{Name: config.ProviderNameCursorAPI, AuthKind: config.AuthKindCursorAPI},
		Cfg:  &config.Root{},
	}
	block := `<tool_calls><tool name="readFile"><args>{"path":"main.go"}</args></tool></tool_calls>`
	turn := llm.AssistantTurnResult{Content: block}
	invs, _, reject, malformed := r.ResolveTurnInvocations(turn, nil)
	if reject || malformed != nil {
		t.Fatalf("reject=%v malformed=%v", reject, malformed)
	}
	if len(invs) != 0 {
		t.Fatalf("bridge must ignore legacy XML without native tool_calls: %v", invs)
	}
}

func TestAugmentNestedCustomSystem_externalToolBridge(t *testing.T) {
	r := &agentruntime.Runtime{
		Prov: &config.Provider{Name: config.ProviderNameCursorAPI, AuthKind: config.AuthKindCursorAPI},
	}
	got, err := r.AugmentNestedCustomSystem("Custom subagent.")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Custom subagent." {
		t.Fatalf("bridge nested must not augment system: got=%q", got)
	}
	if strings.Contains(got, "Legacy text tools force is ON") {
		t.Fatalf("bridge nested must not append legacy_force block: %q", got)
	}
}

func TestToolInvocationSyntaxSection(t *testing.T) {
	if got := prompt.ToolInvocationSyntaxSection(false, false, false); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
	forced := prompt.ToolInvocationSyntaxSection(true, true, false)
	if !strings.Contains(forced, "<tool_calls>") || !strings.Contains(forced, "force is ON") {
		t.Fatalf("forced: %q", forced)
	}
	if strings.Contains(forced, "createPlan") {
		t.Fatalf("deferred forced must not include plan examples: %q", forced)
	}
	optional := prompt.ToolInvocationSyntaxSection(true, false, false)
	if !strings.Contains(optional, "Optional legacy") || !strings.Contains(optional, "native API tool_calls") {
		t.Fatalf("optional: %q", optional)
	}
}

func TestAugmentNestedCustomSystem_skipsFullTemplate(t *testing.T) {
	r := &agentruntime.Runtime{Cfg: &config.Root{Tools: config.Tools{Legacy: true, LegacyForce: true}}}
	full := "preamble\n\n## Available tools\n\nshell: ..."
	got, err := r.AugmentNestedCustomSystem(full)
	if err != nil || got != full {
		t.Fatalf("err=%v got=%q", err, got)
	}
}

func TestAugmentNestedCustomSystem_legacyOptional(t *testing.T) {
	r := &agentruntime.Runtime{Cfg: &config.Root{Tools: config.Tools{Legacy: true}}}
	got, err := r.AugmentNestedCustomSystem("You are a reviewer.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "You are a reviewer.") || !strings.Contains(got, "<tool_calls>") {
		t.Fatalf("got=%q", got)
	}
	if strings.Contains(got, "## Available tools\n\n") {
		t.Fatalf("optional should not append tool dump: %q", got)
	}
}

func TestAugmentNestedCustomSystem_legacyForce(t *testing.T) {
	r := &agentruntime.Runtime{Cfg: &config.Root{Tools: config.Tools{Legacy: true, LegacyForce: true}}}
	got, err := r.AugmentNestedCustomSystem("Custom subagent.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Custom subagent.") || !strings.Contains(got, "force is ON") || !strings.Contains(got, "## Available tools") {
		t.Fatalf("got=%q", got)
	}
	if !strings.Contains(got, "name: stat") {
		t.Fatalf("want deferred tool dump: %q", got)
	}
}

func TestCursorProviderPreservesInteractionSurface(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if err := prompt.EnsureTemplatesInstalled(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"agent", "chat"} {
		for _, surface := range []string{prompt.SurfaceDesktop, prompt.SurfaceWeb, prompt.SurfaceTerminal, prompt.SurfaceMachine} {
			t.Run(mode+"/"+surface, func(t *testing.T) {
				r := &agentruntime.Runtime{Mode: mode, Surface: surface, Cfg: &config.Root{}, Prov: &config.Provider{Name: config.ProviderNameCursorAPI, AuthKind: config.AuthKindCursorAPI}}
				got, err := r.SystemPromptForTest(false)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(got, "Interaction surface: "+surface) {
					t.Fatalf("prompt does not preserve surface %q", surface)
				}
				if strings.Contains(got, "Cursor is the display surface") || strings.Contains(got, "relayed through the Cursor IDE") {
					t.Fatal("prompt confuses provider with display surface")
				}
				for _, want := range []string{"Cursor proxy", "ASD-STE100", "Before declaring a technical limitation", "Presume good faith"} {
					if !strings.Contains(got, want) {
						t.Fatalf("prompt is missing %q", want)
					}
				}
			})
		}
	}
}
