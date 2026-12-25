package agentruntime

import (
	"context"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/release"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func (r *Runtime) refreshHelperCheck(ctx context.Context, force bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	check := release.SettledHelper
	if force {
		check = release.CheckHelper
	}
	status, err := check(ctx)
	label := ""
	if err == nil && status.Offered() {
		label = status.Label
	}
	r.updateMu.Lock()
	r.helperUpdate = label
	r.updateMu.Unlock()
	return label, err
}

func (r *Runtime) cachedHelperUpdate() string {
	r.updateMu.Lock()
	defer r.updateMu.Unlock()
	return r.helperUpdate
}

func (r *Runtime) bannerNotice(update *updater.Notice) *updater.Notice {
	helper := r.cachedHelperUpdate()
	if helper == "" || (r.Cfg != nil && r.Cfg.HelperAutoUpdate()) {
		return update
	}
	notice := updater.Notice{}
	if update != nil {
		notice = *update
	}
	notice.Helper = helper
	return &notice
}

func (r *Runtime) installHelperUpdate(ctx context.Context) error {
	if err := release.UpgradeHelper(ctx, r.Out); err != nil {
		return err
	}
	r.updateMu.Lock()
	r.helperUpdate = ""
	r.updateMu.Unlock()
	return nil
}

func (r *Runtime) tryAutoHelperUpdate(ctx context.Context) {
	pending := r.cachedHelperUpdate()
	if pending == "" || r.Cfg == nil || !r.Cfg.HelperAutoUpdate() {
		return
	}
	commands.PrintSystemf(r.Out, "helper_update=automatic: installing solomonh %s", pending)
	if err := r.installHelperUpdate(ctx); err != nil {
		commands.PrintSystemErr(r.Out, err)
		commands.PrintSystem(r.Out, "Run /upgrade to retry the solomonh helper update.")
	}
}
