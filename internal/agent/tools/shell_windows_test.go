package tools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestWindowsShellWebApproval(t *testing.T) {
	const command = "echo solomon-shell-approved"
	denied := errors.New("denied by user")
	env := &Env{ProjRoot: t.TempDir()}
	for _, mode := range []string{"ask", "ask-new-links"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			decision := denied
			ctx := webaccess.WithPolicy(context.Background(), mode, func(_ context.Context, req webaccess.Request, gotMode string) error {
				calls++
				if gotMode != mode || req.Command != command || !req.OneTime || req.Reusable {
					t.Fatalf("unexpected approval request: %+v, mode %q", req, gotMode)
				}
				return decision
			})
			if result, err := runShell(ctx, env, nil, command, "test shell approval"); result != nil || !errors.Is(err, denied) {
				t.Fatalf("denied shell returned %v, %v", result, err)
			}
			decision = nil
			result, err := runShell(ctx, env, nil, command, "test shell approval")
			if err != nil {
				t.Fatal(err)
			}
			output := result.(map[string]any)
			if output["exit"] != 0 || !strings.Contains(output["output"].(string), "solomon-shell-approved") || calls != 2 {
				t.Fatalf("approved shell returned %v after %d approval requests", output, calls)
			}
		})
	}
}
