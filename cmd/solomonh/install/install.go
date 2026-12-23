// Package install puts the Agent Permissions helper (solomonh) in its
// protected location: the newest signed revision of the current release, or
// one built from the checkout for local testing. It also verifies helpers
// against every signed revision of the release.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func PermissionHelper(ctx context.Context, output io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	release, err := latestRelease(ctx, "")
	if errors.Is(err, ErrNoSignedHelper) {
		fmt.Fprintf(output, "Agent Permissions unchanged: release %s has no signed %s helper.\n", release.Tag, runtime.GOOS)
		return nil
	}
	if err != nil {
		return err
	}
	if installed, err := agentpermissions.InstalledHelper(); err == nil {
		if digest, err := updater.FileSHA256(installed); err == nil && digest == release.Digest {
			return ensureService(ctx, installed, output)
		}
	}
	return Update(ctx, release, TerminalElevation, output)
}

func Update(ctx context.Context, release Release, elevation Elevation, output io.Writer) error {
	staged, err := Download(ctx, release, nil)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	defer removeOnInterrupt(staged)()
	fmt.Fprintln(output, "Installing the signed solomonh helper requires administrator authorization.")
	if err := InstallStaged(ctx, staged, release, elevation, output); err != nil {
		return err
	}
	fmt.Fprintf(output, "Signed solomonh helper installed (%s).\n", release.Label())
	return nil
}

// UpdateWithSolomon installs an outdated helper as part of a Solomon update.
// It runs before Solomon restarts, so the new daemon meets the new helper. A
// failure or a refused authorization does not stop the Solomon update.
func UpdateWithSolomon(ctx context.Context, output io.Writer) {
	status, err := Check(ctx)
	if err == nil && status.UpdateAvailable {
		fmt.Fprintf(output, "Installing solomonh helper %s...\n", status.Release.Label())
		err = Update(ctx, status.Release, TerminalElevation, output)
	}
	if err != nil {
		fmt.Fprintf(output, "The solomonh helper was not updated: %v\nSolomon is updated anyway; run solomon upgrade again to retry the helper.\n", err)
	}
}

func (r Release) Label() string {
	if r.Revision > 1 {
		return fmt.Sprintf("%s r%d", r.Tag, r.Revision)
	}
	return r.Tag
}
