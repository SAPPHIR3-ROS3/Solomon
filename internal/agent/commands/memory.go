package commands

import (
	"context"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/console"
)

func Memory(d Deps, parts []string) error {
	var text strings.Builder
	if err := console.Run(context.Background(), parts[1:], &text, true); err != nil {
		return err
	}
	PrintSystem(d.Out, strings.TrimRight(text.String(), "\n"))
	return nil
}
