package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func (p Policy) scope() string {
	if p.unrestricted() {
		return ""
	}
	scope, _ := json.Marshal([]any{p.Level, p.Backend, p.Files, p.Allowed, p.WebManaged, p.Web})
	return string(scope)
}

func (p Policy) launcher() session.Launcher {
	if p.unrestricted() {
		return nil
	}
	return func(_ context.Context, cmd *exec.Cmd) (func() error, func(), error) {
		lifetime := context.Background()
		if p.Managed {
			lifetime = usage.WithPolicy(lifetime, usage.Policy{
				Level: p.Level, Backend: p.Backend, Root: p.Root, Files: p.Files, Allowed: p.Allowed, Environment: p.Environment,
			})
		}
		if p.WebManaged {
			lifetime = webaccess.WithPolicy(lifetime, p.Web, func(context.Context, webaccess.Request, string) error {
				return fmt.Errorf("language servers cannot ask for web approval; Web must be open")
			})
		}
		cleanup, err := isolation.Prepare(lifetime, cmd, p.host())
		if err != nil {
			return nil, nil, err
		}
		return func() error { return isolation.Start(cmd) }, cleanup, nil
	}
}
