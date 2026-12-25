package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/release"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func updateNotice(status release.Update) *updater.Notice {
	if !status.Offered() {
		return nil
	}
	return &updater.Notice{Current: status.Current, Latest: status.Latest}
}

func (r *Runtime) refreshUpdateCheck(ctx context.Context, force bool) (*updater.Notice, error) {
	r.updateMu.Lock()
	if !force && r.updateChecked {
		n := r.updateNotice
		err := r.updateCheckErr
		r.updateMu.Unlock()
		return n, err
	}
	r.updateMu.Unlock()

	check := release.Settled
	if force {
		check = func(ctx context.Context) (release.Update, error) { return release.Check(ctx, false) }
	}
	status, err := check(ctx)
	notice := updateNotice(status)

	r.updateMu.Lock()
	r.updateChecked = true
	r.updateCheckErr = err
	r.updateNotice = notice
	r.updateMu.Unlock()
	return notice, err
}

func (r *Runtime) checkForUpgrade(ctx context.Context) (*updater.Notice, error) {
	status, err := release.Check(ctx, true)
	return updateNotice(status), err
}

func (r *Runtime) installUpdate(ctx context.Context, tag string) error {
	r.setPendingUpdateTag(tag)
	return release.Upgrade(ctx, r.Out)
}

func (r *Runtime) tryAutoUpdateInstall(ctx context.Context) (tag string, ok bool) {
	notice := r.cachedUpdateNotice()
	if notice == nil || r.Cfg == nil || !r.Cfg.AutoUpdateEnabled() || updater.IsDevelopmentVersion(notice.Current) {
		return "", false
	}
	err := release.Upgrade(ctx, r.Out)
	if errors.Is(err, updater.ErrRestartScheduled) {
		return notice.Latest, true
	}
	if err != nil {
		commands.PrintSystemErr(r.Out, err)
		commands.PrintSystem(r.Out, updater.InstallFallbackMessage(notice.Latest))
	}
	return "", false
}

func (r *Runtime) cachedUpdateNotice() *updater.Notice {
	r.updateMu.Lock()
	defer r.updateMu.Unlock()
	return r.updateNotice
}

func (r *Runtime) setPendingUpdateTag(tag string) {
	r.pendingUpdateTag = strings.TrimSpace(tag)
}

func (r *Runtime) takePendingUpdateTag() string {
	tag := r.pendingUpdateTag
	r.pendingUpdateTag = ""
	return tag
}

// exitForUpdateRestart leaves the terminal to the daemon, which is about to
// restart into the new version.
func (r *Runtime) exitForUpdateRestart(ctx context.Context, leadLine, tag string) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		commands.PrintSystemErr(r.Out, fmt.Errorf("update restart: missing release tag"))
		os.Exit(1)
	}
	r.shutdownForUpdateRestart(leadLine, tag)
	// Keep the PTY alive until the daemon stops. Its clients then receive the
	// restart notification and reconnect to the new daemon.
	if err := release.WaitRestart(ctx, tag); err != nil {
		commands.PrintSystemErr(r.Out, fmt.Errorf("update restart: %w", err))
		commands.PrintSystem(r.Out, updater.InstallFallbackMessage(tag))
		os.Exit(1)
	}
	os.Exit(0)
}
