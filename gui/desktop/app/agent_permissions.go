package app

import (
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	helperinstall "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var permissionDialog sync.Mutex

func (b *ServerBridge) AgentPermissionHelperAvailable() bool {
	_, err := agentpermissions.InstalledHelper()
	return err == nil
}

func (b *ServerBridge) ChangeAgentFilePermission(level, target string) error {
	return b.changeAgentPermission("files", level, target)
}

func (b *ServerBridge) ChangeAgentUsagePermission(level, target string) error {
	return b.changeAgentPermission("usage", level, target)
}

func (b *ServerBridge) ChangeIsolationBackend(backend string) error {
	if b.ctx == nil {
		return fmt.Errorf("Desktop is not initialized")
	}
	for _, candidate := range isolation.Available(b.ctx) {
		if candidate.Name == backend && candidate.Available {
			return b.changeAgentPermission("backend", backend, "default")
		}
	}
	return fmt.Errorf("isolation backend %s is unavailable", backend)
}

func (b *ServerBridge) ChangeAgentWebPermission(level, target string) error {
	return b.changeAgentPermission("web", level, target)
}

func (b *ServerBridge) changeAgentPermission(category, level, target string) error {
	if b.ctx == nil || agentpermissions.IsAdministrator() {
		return fmt.Errorf("open a non-elevated Solomon desktop to change Agent Permissions")
	}
	if target != "default" && target != "maximum" {
		return fmt.Errorf("invalid Agent Permissions target")
	}
	if !permissionDialog.TryLock() {
		return fmt.Errorf("an Agent Permissions change is already pending")
	}
	defer permissionDialog.Unlock()

	current, err := agentpermissions.Read()
	if err != nil {
		return err
	}
	next, err := current.WithPermission(category, level, target == "default")
	if err != nil || next == current {
		return err
	}
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return fmt.Errorf("install solomonh in the protected system location: %w", err)
	}
	if !agentpermissions.IsLocalTestHelper(helper) {
		if err := helperinstall.VerifyInstalled(b.ctx, helper); err != nil {
			return fmt.Errorf("permission change requires online release verification: %w", err)
		}
	}
	answer, err := wailsruntime.MessageDialog(b.ctx, wailsruntime.MessageDialogOptions{
		Type: wailsruntime.QuestionDialog, Title: "Solomon Agent Permissions",
		Message: current.ChangeSummary(category, next),
		Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
	})
	if err != nil {
		return err
	}
	if answer != "Yes" {
		return fmt.Errorf("permission change cancelled")
	}
	if err := launchPermissionHelper(b.ctx, helper, []string{"permission", category, level, target, current.Digest()}); err != nil {
		return err
	}
	return agentpermissions.SavePreferences()
}
