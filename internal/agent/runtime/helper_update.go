package agentruntime

import (
	"context"
	"fmt"
	"time"

	helperinstall "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func (r *Runtime) refreshHelperCheck(ctx context.Context) (*helperinstall.Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	status, err := helperinstall.Check(ctx)
	var pending *helperinstall.Status
	if err == nil && status.UpdateAvailable {
		pending = &status
	}
	r.updateMu.Lock()
	r.helperUpdate = pending
	r.updateMu.Unlock()
	return pending, err
}

func (r *Runtime) cachedHelperUpdate() *helperinstall.Status {
	r.updateMu.Lock()
	defer r.updateMu.Unlock()
	return r.helperUpdate
}

func (r *Runtime) bannerNotice(update *updater.Notice) *updater.Notice {
	helper := r.cachedHelperUpdate()
	if helper == nil || (r.Cfg != nil && r.Cfg.HelperAutoUpdate()) {
		return update
	}
	notice := updater.Notice{}
	if update != nil {
		notice = *update
	}
	notice.Helper = helper.Release.Label()
	return &notice
}

func (r *Runtime) checkHelperUpdate(ctx context.Context) (string, error) {
	pending, err := r.refreshHelperCheck(ctx)
	if pending == nil {
		return "", err
	}
	return pending.Release.Label(), nil
}

func (r *Runtime) installHelperUpdate(ctx context.Context) error {
	pending := r.cachedHelperUpdate()
	if pending == nil {
		return fmt.Errorf("no solomonh helper update is available")
	}
	if err := helperinstall.Update(ctx, pending.Release, helperinstall.TerminalElevation, r.Out); err != nil {
		return err
	}
	r.updateMu.Lock()
	r.helperUpdate = nil
	r.updateMu.Unlock()
	return nil
}

func (r *Runtime) tryAutoHelperUpdate(ctx context.Context) {
	pending := r.cachedHelperUpdate()
	if pending == nil || r.Cfg == nil || !r.Cfg.HelperAutoUpdate() {
		return
	}
	commands.PrintSystemf(r.Out, "helper_update=automatic: installing solomonh %s", pending.Release.Label())
	if err := r.installHelperUpdate(ctx); err != nil {
		commands.PrintSystemErr(r.Out, err)
		commands.PrintSystem(r.Out, "Run /upgrade to retry the solomonh helper update.")
	}
}
