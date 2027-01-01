package test

import (
	"strings"
	"testing"

	"solomon/internal/prompt"
)

func TestAgentPromptSuggestsVisualToolsOnlyWhereTheyRender(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	for surface, want := range map[string]bool{prompt.SurfaceWeb: true, prompt.SurfaceDesktop: true, prompt.SurfaceTerminal: false, prompt.SurfaceMachine: false} {
		rendered, err := prompt.RenderAgent(prompt.Data{Tools: "t", Syntax: "s", Surface: surface})
		if err != nil {
			t.Fatal(err)
		}
		for name := range visualToolCases {
			if strings.Contains(rendered, "`"+name+"`") != want {
				t.Fatalf("%s: %s suggested=%v, want %v", surface, name, !want, want)
			}
		}
	}
}
