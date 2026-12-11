package agentpermissions

import (
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func (state State) withUsage(category, value string, changeDefault bool) (State, error) {
	current := state.Policy()
	next := state
	if category == "backend" {
		if !config.ValidIsolationBackend(value) {
			return State{}, fmt.Errorf("invalid isolation backend %q", value)
		}
		if value == current.Backend {
			return state, nil
		}
		next.Backend = value
	} else {
		if !config.ValidUsage(value) {
			return State{}, fmt.Errorf("invalid Usage level %q", value)
		}
		next.Usage, next.MaxUsage = current.Usage, current.MaxUsage
		if changeDefault {
			next.Usage = value
		} else {
			next.MaxUsage = value
			if _, err := next.Policy().ResolveUsage(""); err != nil {
				next.Usage = value
			}
		}
		if _, err := next.Policy().ResolveUsage(""); err != nil {
			return State{}, err
		}
		if next.Usage == current.Usage && next.MaxUsage == current.MaxUsage {
			return state, nil
		}
	}
	if state.Revision == ^uint64(0) {
		return State{}, fmt.Errorf("Agent Permissions revision exhausted")
	}
	next.Revision++
	next.Previous = state.Digest()
	return next, nil
}
