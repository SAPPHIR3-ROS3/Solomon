package isolation

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"golang.org/x/sys/windows"
)

// windowsPrivateCapability is in every sandbox token and is used only for
// denial: Solomon state and container engine configuration deny it access.
const windowsPrivateCapability = "S-1-15-3-1024-1069717802-3771164763-3703366666-1070556821-1411306676-1916118109-3824884787-284483527"

var workspaceLocks sync.Map

// windowsWorkspaceRoot is the resolved workspace root that receives a
// persistent grant, or "" when the policy exposes no workspace.
func windowsWorkspaceRoot(policy usage.Policy) string {
	if policy.Files == "none" || policy.Root == "" {
		return ""
	}
	roots, err := allowedRoots(usage.Policy{Files: "workspace", Root: policy.Root})
	if err != nil || len(roots) == 0 {
		return ""
	}
	return roots[0]
}

// PrepareWorkspace applies the persistent sandbox grants for a project before
// its first command, so that command does not wait for the one-time pass over
// a large tree. Commands that arrive meanwhile wait for this pass instead of
// starting another one.
func PrepareWorkspace(root string) error {
	workspace := windowsWorkspaceRoot(usage.Policy{Files: "workspace", Root: root})
	if workspace == "" {
		return fmt.Errorf("resolve workspace %q", root)
	}
	_, err := grantWindowsPaths(context.Background(), withGitDirectory([]string{workspace}, workspace), workspace, nil, nil)
	return err
}

// PrepareTools applies the one-time grants for the sandbox PATH: tool
// directories, their link targets and their ancestors. On a CI runner or a
// machine with large tool installations this takes longer than a command's
// timeout, so the server runs it at startup.
func PrepareTools() {
	grantWindowsToolDirs(filepath.SplitList(windowsSandboxPath()))
}

// workspaceCapabilitySID derives a stable capability for one workspace root.
// Only Solomon's sandbox tokens carry it, and only for that workspace.
func workspaceCapabilitySID(root string) (*windows.SID, error) {
	sum := sha256.Sum256([]byte("solomon-workspace-v1\x00" + strings.ToLower(root)))
	name := "S-1-15-3-1024"
	for i := 0; i < len(sum); i += 4 {
		name += fmt.Sprintf("-%d", binary.LittleEndian.Uint32(sum[i:]))
	}
	return windows.StringToSid(name)
}

// grantWindowsWorkspace authorizes the workspace capability on root once; the
// inheritable entry then covers every existing and future file in the tree.
func grantWindowsWorkspace(root string, access windows.ACCESS_MASK) (*windows.SID, error) {
	sid, err := workspaceCapabilitySID(root)
	if err != nil {
		return nil, err
	}
	lock, _ := workspaceLocks.LoadOrStore(strings.ToLower(root), new(sync.Mutex))
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if granted, err := aclHasInheritableEntry(root, sid, windows.ACCESS_ALLOWED_ACE_TYPE, access); err != nil {
		return nil, err
	} else if granted {
		return sid, nil
	}
	if err := containerACL(root, sid, windows.GRANT_ACCESS, access, true); err != nil {
		return nil, fmt.Errorf("ACL change for %q: %w", root, err)
	}
	return sid, nil
}

// denyWindowsPrivate keeps a private directory inside a workspace closed to
// every sandbox token, permanently, like the workspace grant above it.
func denyWindowsPrivate(path string, sid *windows.SID) error {
	if denied, err := aclHasInheritableEntry(path, sid, windows.ACCESS_DENIED_ACE_TYPE, privateFilesDeny); err != nil || denied {
		return err
	}
	return containerACL(path, sid, windows.DENY_ACCESS, privateFilesDeny, true)
}

// aclHasInheritableEntry reports whether path has an explicit entry of the
// given type for sid that covers access and is inherited by the whole tree.
func aclHasInheritableEntry(path string, sid *windows.SID, aceType byte, access windows.ACCESS_MASK) (bool, error) {
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	acl, _, err := descriptor.DACL()
	if err != nil || acl == nil {
		return false, err
	}
	const inherit = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return false, err
		}
		if ace.Header.AceType == aceType && ace.Header.AceFlags&windows.INHERITED_ACE == 0 &&
			ace.Header.AceFlags&inherit == inherit &&
			windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), sid) && mappedFileAccess(ace.Mask)&access == access {
			return true, nil
		}
	}
	return false, nil
}
