package app

import (
	"fmt"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var permissionDialog sync.Mutex

func (b *ServerBridge) AgentPermissionHelperAvailable() bool {
	_, err := agentpermissions.InstalledHelper()
	return err == nil
}

func (b *ServerBridge) ChangeAgentFilePermission(level, target string) error {
	if b.ctx == nil || agentpermissions.IsAdministrator() {
		return fmt.Errorf("open a non-elevated Solomon desktop to change Agent Permissions")
	}
	if target != "default" && target != "maximum" {
		return fmt.Errorf("invalid Files permission target")
	}
	if !permissionDialog.TryLock() {
		return fmt.Errorf("an Agent Permissions change is already pending")
	}
	defer permissionDialog.Unlock()

	current, err := agentpermissions.Read()
	if err != nil {
		return err
	}
	next, err := current.WithFileAccess(level, target == "default")
	if err != nil || next == current {
		return err
	}
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return fmt.Errorf("install solomonh in the protected system location: %w", err)
	}
	if !agentpermissions.IsLocalTestHelper(helper) {
		if err := updater.VerifyInstalledPermissionHelper(b.ctx, helper); err != nil {
			return fmt.Errorf("permission change requires online release verification: %w", err)
		}
	}
	answer, err := wailsruntime.MessageDialog(b.ctx, wailsruntime.MessageDialogOptions{
		Type: wailsruntime.QuestionDialog, Title: "Solomon Agent Permissions",
		Message: fmt.Sprintf("Files default: %s → %s\nFiles maximum: %s → %s", current.Files, next.Files, current.MaxFiles, next.MaxFiles),
		Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
	})
	if err != nil {
		return err
	}
	if answer != "Yes" {
		return fmt.Errorf("permission change cancelled")
	}
	return launchPermissionHelper(b.ctx, helper, []string{"permission", "files", level, target, current.Digest()})
}
