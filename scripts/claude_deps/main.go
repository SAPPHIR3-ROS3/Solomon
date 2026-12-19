// claude_deps provisions Claude Sub dependencies before a source installation.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := claude.PrepareDependencies(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
