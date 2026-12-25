package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const (
	pollInterval   = 200 * time.Millisecond
	restartTimeout = 5 * time.Minute
)

func Status(ctx context.Context) (Update, error) {
	var status Update
	err := daemon.Call(ctx, http.MethodGet, updatePath, nil, &status)
	return status, err
}

// Check asks the daemon to look for a release now. An explicit check also
// offers the release that replaces a development build.
func Check(ctx context.Context, explicit bool) (Update, error) {
	var status Update
	if err := daemon.Call(ctx, http.MethodPost, updatePath, Action{Action: "check", Explicit: explicit}, &status); err != nil {
		return status, err
	}
	if status.CheckError != "" {
		return status, errors.New(status.CheckError)
	}
	return status, nil
}

// Settled returns the last known offer, after a check in progress.
func Settled(ctx context.Context) (Update, error) {
	for {
		status, err := Status(ctx)
		if err != nil || status.Phase != PhaseChecking {
			return status, err
		}
		if err := pause(ctx); err != nil {
			return status, err
		}
	}
}

// Upgrade downloads and installs the offered release, with the helper that
// belongs to it. It returns updater.ErrRestartScheduled when the daemon is
// about to restart into the new version.
func Upgrade(ctx context.Context, out io.Writer) error {
	updateShellProfile(ctx, out)
	started, helperDone := false, false
	for {
		status, err := Status(ctx)
		if err != nil {
			return err
		}
		next := ""
		switch status.Phase {
		case PhaseIdle:
			return errors.New("no update is available")
		case PhaseRestarting:
			return updater.ErrRestartScheduled
		case PhaseAvailable:
			if started && status.Error != "" {
				return errors.New(status.Error)
			}
			started, next = true, "download"
		case PhaseReady:
			if !helperDone {
				helperDone = true
				installWithUpdate(ctx, out)
				continue
			}
			next = "install"
		}
		if next != "" {
			if err := post(ctx, updatePath, Action{Action: next, WithoutHelper: true}, nil); err != nil {
				return err
			}
			continue
		}
		if err := pause(ctx); err != nil {
			return err
		}
	}
}

// WaitRestart follows an upgrade until the daemon of version tag answers.
func WaitRestart(ctx context.Context, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, restartTimeout)
	defer cancel()
	for {
		if err := pause(ctx); err != nil {
			return errors.New("the new Solomon version did not start; read logs/update/update.log in the Solomon home")
		}
		daemon.Forget()
		state, err := daemon.LoadRunningState(ctx)
		if err != nil {
			continue
		}
		if state.Version == tag {
			return nil
		}
		var status Update
		if daemon.JSON(ctx, http.MethodGet, updatePath, nil, &status) == nil && status.Phase != PhaseRestarting && status.Error != "" {
			return errors.New(status.Error)
		}
	}
}

func CheckHelper(ctx context.Context) (Helper, error) {
	var status Helper
	if err := daemon.Call(ctx, http.MethodPost, helperPath, Action{Action: "check"}, &status); err != nil {
		return status, err
	}
	if status.CheckError != "" {
		return status, errors.New(status.CheckError)
	}
	return status, nil
}

func SettledHelper(ctx context.Context) (Helper, error) {
	for {
		var status Helper
		err := daemon.Call(ctx, http.MethodGet, helperPath, nil, &status)
		if err != nil || status.Phase != PhaseChecking {
			return status, err
		}
		if err := pause(ctx); err != nil {
			return status, err
		}
	}
}

// UpgradeHelper installs the offered solomonh with the authorization prompt of
// this terminal. The daemon downloads it; the signature is verified here again
// because the file is about to run as administrator.
func UpgradeHelper(ctx context.Context, out io.Writer) error {
	started := false
	for {
		status, err := SettledHelper(ctx)
		if err != nil {
			return err
		}
		switch status.Phase {
		case PhaseReady:
			return installClaimed(ctx, out)
		case PhaseAvailable:
			if started && status.Error != "" {
				return errors.New(status.Error)
			}
			started = true
			if err := post(ctx, helperPath, Action{Action: "download"}, nil); err != nil {
				return err
			}
		case PhaseDownloading:
			if err := pause(ctx); err != nil {
				return err
			}
		case PhaseInstalling:
			return errors.New("the solomonh helper is already being installed")
		default:
			return errors.New("no solomonh helper update is available")
		}
	}
}

func installClaimed(ctx context.Context, out io.Writer) (err error) {
	var claimed Helper
	if err := daemon.JSON(ctx, http.MethodPost, helperPath, Action{Action: "claim"}, &claimed); err != nil {
		return err
	}
	defer func() {
		result := Action{Action: "finish"}
		if err != nil {
			result.Error = err.Error()
		}
		err = errors.Join(err, daemon.JSON(context.WithoutCancel(ctx), http.MethodPost, helperPath, result, nil))
	}()
	signed, err := install.Latest(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Installing the signed solomonh helper requires administrator authorization.")
	if err := install.InstallStaged(ctx, claimed.Staged, signed, install.TerminalElevation, out); err != nil {
		return err
	}
	fmt.Fprintf(out, "Signed solomonh helper installed (%s).\n", signed.Label())
	return nil
}

// installWithUpdate installs the helper downloaded with an update of Solomon.
// A refused authorization does not stop the update.
func installWithUpdate(ctx context.Context, out io.Writer) {
	status, err := SettledHelper(ctx)
	if err != nil || status.Phase != PhaseReady {
		return
	}
	fmt.Fprintf(out, "Installing solomonh helper %s...\n", status.Label)
	if err := installClaimed(ctx, out); err != nil {
		fmt.Fprintf(out, "The solomonh helper was not updated: %v\nSolomon is updated anyway; run solomon upgrade again to retry the helper.\n", err)
	}
}

func Channel(ctx context.Context) (string, error) {
	var settings config.GUISettings
	if err := daemon.Call(ctx, http.MethodGet, settingsPath, nil, &settings); err != nil {
		return "", err
	}
	channel, _ := settings.Advanced["update_channel"].(string)
	return channel, nil
}

func SetChannel(ctx context.Context, channel string) error {
	value, err := json.Marshal(channel)
	if err != nil {
		return err
	}
	change := map[string]any{"advanced": map[string]json.RawMessage{"update_channel": value}}
	return daemon.Call(ctx, http.MethodPatch, settingsPath, change, nil)
}

// post ignores a conflict: another surface may have moved the update on, and
// the next status tells how to continue.
func post(ctx context.Context, path string, request Action, out any) error {
	err := daemon.JSON(ctx, http.MethodPost, path, request, out)
	var refusal *daemon.Refusal
	if errors.As(err, &refusal) {
		if refusal.Status == http.StatusConflict {
			return pause(ctx)
		}
		if refusal.Message != "" {
			return errors.New(refusal.Message)
		}
	}
	return err
}

func pause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(pollInterval):
		return nil
	}
}
