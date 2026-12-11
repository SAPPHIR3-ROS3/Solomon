package commands

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func slashWorktrees(d Deps, parts []string) error {
	input := ""
	if len(parts) > 1 {
		input = parts[1]
	}
	projectID := ""
	if input == "project" || strings.HasPrefix(input, "project ") || strings.HasPrefix(input, "project\t") {
		if d.ProjHex == "" {
			return fmt.Errorf("no current project")
		}
		projectID = d.ProjHex
		input = strings.TrimSpace(strings.TrimPrefix(input, "project"))
		if input == "" {
			return fmt.Errorf("usage: /worktrees project \"<directory>\"")
		}
	}
	if input == "" {
		directory, err := config.WorktreeDirectory("")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(d.Out, directory)
		return err
	}
	if len(input) < 2 || input[0] != '"' || input[len(input)-1] != '"' || strings.Contains(input[1:len(input)-1], "\"") {
		return fmt.Errorf("usage: /worktrees \"<directory>\" or /worktrees project \"<directory>\"")
	}
	directory, err := config.SetWorktreeDirectory(projectID, input[1:len(input)-1], d.ProjRoot)
	if err != nil {
		return err
	}
	scope := "Global"
	if projectID != "" {
		scope = "Project"
	}
	_, err = fmt.Fprintf(d.Out, "%s worktree directory: %s\n", scope, directory)
	return err
}
