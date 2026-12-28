package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
)

const allowedHostsPath = "/__solomon/allowed-hosts"

func runHostAccess(ctx context.Context, out io.Writer, args []string) error {
	var hosts []string
	switch {
	case len(args) == 0:
		if err := daemon.Call(ctx, http.MethodGet, allowedHostsPath, nil, &hosts); err != nil {
			return err
		}
	case len(args) == 2 && (args[1] == "on" || args[1] == "off"):
		change := map[string]any{"host": args[0], "allowed": args[1] == "on"}
		if err := daemon.Call(ctx, http.MethodPatch, allowedHostsPath, change, &hosts); err != nil {
			return err
		}
	default:
		return errors.New("Usage: access host [<name> <on|off>]")
	}
	if len(hosts) == 0 {
		_, err := fmt.Fprintln(out, "No additional host names allowed.")
		return err
	}
	for _, host := range hosts {
		if _, err := fmt.Fprintln(out, host); err != nil {
			return err
		}
	}
	return nil
}
