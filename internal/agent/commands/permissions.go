package commands

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"io"
	"os"
	"strings"
)

func RunAgentPermissions(out io.Writer, args []string) error {
	policy := agentpermissions.Active()
	if len(args) == 0 {
		_, err := fmt.Fprintf(out, "Files default: %s; maximum: %s\nWeb default: %s; maximum: %s\nUsage default: %s; maximum: %s; backend: %s\n/agent-permissions <files|web|usage> <default|maximum> [level]\n/agent-permissions usage backend [internal|docker|podman]\n/agent-permissions web approved <list|search|revoke> [link or section]\n", policy.Files, policy.MaxFiles, policy.Web, policy.MaxWeb, policy.Usage, policy.MaxUsage, policy.Backend)
		return err
	}
	category := args[0]
	if category == "web" && len(args) >= 2 && args[1] == "approved" {
		return runApprovedLinks(out, args[2:])
	}
	if category != "files" && category != "web" && category != "usage" {
		return fmt.Errorf("choose files, web or usage")
	}
	if len(args) == 1 {
		switch category {
		case "files":
			fmt.Fprintf(out, "default %s\nmaximum %s\n", policy.Files, policy.MaxFiles)
		case "web":
			fmt.Fprintf(out, "default %s\nmaximum %s\n", policy.Web, policy.MaxWeb)
		case "usage":
			fmt.Fprintf(out, "default %s\nmaximum %s\nbackend %s\n", policy.Usage, policy.MaxUsage, policy.Backend)
		}
		return nil
	}
	target := args[1]
	if target == "backend" && category == "usage" {
		if len(args) == 2 {
			fmt.Fprintf(out, "Current backend: %s\n", policy.Backend)
			for _, item := range isolation.Available(context.Background()) {
				if item.Available {
					fmt.Fprintln(out, item.Name)
				}
			}
			return nil
		}
		category, target = "backend", "default"
	} else if target != "default" && target != "maximum" {
		return fmt.Errorf("choose default or maximum")
	}
	if len(args) == 2 {
		value := policy.Files
		switch category {
		case "files":
			if target == "maximum" {
				value = policy.MaxFiles
			}
		case "web":
			value = policy.Web
			if target == "maximum" {
				value = policy.MaxWeb
			}
		case "usage":
			value = policy.Usage
			if target == "maximum" {
				value = policy.MaxUsage
			}
		}
		_, err := fmt.Fprintln(out, value)
		return err
	}
	if len(args) != 3 {
		return fmt.Errorf("provide exactly one permission level")
	}
	return changePermission(out, category, args[2], target)
}

func changePermission(out io.Writer, category, level, target string) error {
	current, err := agentpermissions.Read()
	if err != nil {
		return err
	}
	next, err := current.WithPermission(category, level, target == "default")
	if err != nil || current == next {
		return err
	}
	if category == "backend" {
		found := false
		for _, backend := range isolation.Available(context.Background()) {
			if backend.Name == level && backend.Available {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("backend %s is unavailable", level)
		}
	}
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	args := []string{"permission", category, level, target, current.Digest()}
	if agentpermissions.IsAdministrator() {
		cmd := childproc.Command(helper, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("system permission authorization failed: %w", err)
		}
	} else if err := agentpermissions.Elevate(context.Background(), helper, args); err != nil {
		return err
	}

	if err := agentpermissions.SavePreferences(); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, strings.Title(category)+" permissions updated")
	return err
}
