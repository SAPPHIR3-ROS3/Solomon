package webbridge

import (
	"context"
	"os/exec"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
)

// applyWFP blocks direct traffic of a proxied command through the helper's
// WFP service, unless direct access was approved.
func applyWFP(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	if DirectApproved(ctx) {
		return func() {}, nil
	}
	return wfp.Apply(cmd)
}
