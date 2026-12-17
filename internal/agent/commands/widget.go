package commands

import (
	"fmt"
	"strconv"
)

// Widget opens the fullscreen carousel for /widget <id> [n].
func Widget(d Deps, parts []string) error {
	if len(parts) < 2 || len(parts) > 3 {
		return fmt.Errorf("usage: /widget <id> [n]")
	}
	start := 1
	if len(parts) == 3 {
		n, err := strconv.Atoi(parts[2])
		if err != nil || n < 1 {
			return fmt.Errorf("usage: /widget <id> [n]: n must be a positive item number")
		}
		start = n
	}
	if d.BrowseWidget == nil {
		return fmt.Errorf("widgets are unavailable here")
	}
	return d.BrowseWidget(parts[1], start)
}
