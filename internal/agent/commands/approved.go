package commands

import (
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/docs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"io"
	"strings"
)

func runApprovedLinks(out io.Writer, args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	var broker webaccess.Broker
	grants, err := broker.Grants()
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("list accepts no arguments")
		}
	case "search":
		if len(args) < 2 {
			return fmt.Errorf("provide search text")
		}
		urls := make([]string, len(grants))
		for i, g := range grants {
			urls[i] = g.Label()
		}
		matches := docs.BestTextMatches(urls, strings.Join(args[1:], " "), 5)
		selected := make([]webaccess.Grant, 0, len(matches))
		for _, i := range matches {
			selected = append(selected, grants[i])
		}
		grants = selected
	case "revoke":
		if len(args) < 2 {
			return fmt.Errorf("provide the approved link or section")
		}
		target := strings.Join(args[1:], " ")
		for _, grant := range grants {
			if grant.Label() == target || (grant.URL != "" && grant.URL == target) {
				if err := broker.Revoke(grant); err != nil {
					return err
				}
			}
		}
		_, err := fmt.Fprintln(out, "Approval revoked")
		return err
	default:
		return fmt.Errorf("choose list, search or revoke")
	}
	for _, grant := range grants {
		scope := "link"
		if grant.Section {
			scope = "section"
		} else if grant.AllChats || grant.URL == "" {
			scope = "permission"
		}
		if _, err := fmt.Fprintf(out, "%s %s\n", scope, grant.Label()); err != nil {
			return err
		}
	}
	return nil
}
