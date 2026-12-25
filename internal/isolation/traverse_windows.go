package isolation

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"golang.org/x/sys/windows"
)

// windowsTraverseCapability is in every sandbox token. Solomon grants it only
// windowsTraverseAccess on the directories above sandbox roots: enough for
// tools that inspect every path component (PowerShell 7 relative path
// normalization, git working directory resolution, repository discovery and
// directory creation) without reading the files those directories contain. The entries are
// permanent and idempotent, so each ancestor is written at most once.
const windowsTraverseCapability = "S-1-15-3-1024-1717150709-2413068925-3843325434-2741620144-2822647749-1882552975-1886988002-2605088309"

// FILE_LIST_DIRECTORY is needed by GetLongPathName, which recent Git for
// Windows uses to read its working directory. It reveals entry names only:
// the entry is not inherited, so files and subdirectories stay closed.
const windowsTraverseAccess = windows.FILE_LIST_DIRECTORY | windows.FILE_READ_ATTRIBUTES | windows.FILE_TRAVERSE | windows.SYNCHRONIZE

var (
	procSetSecurityDescriptorDacl = windows.NewLazySystemDLL("advapi32.dll").NewProc("SetSecurityDescriptorDacl")
	traverseGranted               sync.Map
)

func traverseCapabilitySID() (*windows.SID, error) {
	return windows.StringToSid(windowsTraverseCapability)
}

// grantWindowsAncestors is best effort: a directory whose DACL Solomon cannot
// change, such as a drive root in a non-elevated session, is logged and left
// alone, and commands that do not inspect it keep working. Solomon's private
// home and its contents are skipped: a socket directory inside it does not
// make the home part of the sandbox's view. Only the directories between the
// home and a Solomon worktree get the entry, because Git inspects them.
func grantWindowsAncestors(roots []string, privateHome string) {
	sid, err := traverseCapabilitySID()
	if err != nil {
		return
	}
	for _, root := range roots {
		path := filepath.Clean(root)
		worktrees := ""
		if privateHome != "" && solomonWorktree(root) != "" {
			worktrees = filepath.Join(privateHome, "worktrees")
		}
		for {
			parent := filepath.Dir(path)
			if parent == path {
				break
			}
			path = parent
			key := filepath.Clean(path)
			if privateHome != "" && windowsPathWithin(privateHome, key) && (worktrees == "" || !windowsPathWithin(worktrees, key)) {
				continue
			}
			if _, done := traverseGranted.Load(key); done {
				continue
			}
			if err := grantTraverse(key, sid); err != nil {
				logging.Diagnostic("sandbox ancestor traverse grant skipped", map[string]any{"path": key, "error": err.Error()})
			}
			traverseGranted.Store(key, true)
		}
	}
}

func grantTraverse(path string, sid *windows.SID) error {
	aclMutex.Lock()
	defer aclMutex.Unlock()
	defer lockPermissions(path)()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.READ_CONTROL|windows.WRITE_DAC,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		// Without WRITE_DAC there is nothing to change; check whether the
		// entry is already there before reporting a failure.
		if granted, readErr := hasTraverseGrant(path, sid); readErr == nil && granted {
			return nil
		}
		return err
	}
	defer windows.CloseHandle(handle)
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	if acl == nil {
		return nil // a NULL DACL already allows everything
	}
	if aclHasTraverse(acl, sid) {
		return nil
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return err
	}
	updated, err := aclWithContainerEntry(acl, sid, windows.GRANT_ACCESS, windowsTraverseAccess, windows.NO_INHERITANCE)
	if err != nil {
		return err
	}
	absolute, err := windows.NewSecurityDescriptor()
	if err != nil {
		return err
	}
	if ok, _, callErr := procSetSecurityDescriptorDacl.Call(uintptr(unsafe.Pointer(absolute)), 1, uintptr(unsafe.Pointer(updated)), 0); ok == 0 {
		return callErr
	}
	bits := windows.SECURITY_DESCRIPTOR_CONTROL(windows.SE_DACL_AUTO_INHERITED | windows.SE_DACL_PROTECTED)
	if err := absolute.SetControl(bits, control&bits); err != nil {
		return err
	}
	// SetKernelObjectSecurity writes this directory only. SetNamedSecurityInfo
	// would walk every descendant, which on a drive root takes minutes.
	return windows.SetKernelObjectSecurity(handle, windows.DACL_SECURITY_INFORMATION, absolute)
}

func hasTraverseGrant(path string, sid *windows.SID) (bool, error) {
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return false, err
	}
	return acl == nil || aclHasTraverse(acl, sid), nil
}

func aclHasTraverse(acl *windows.ACL, sid *windows.SID) bool {
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return false
		}
		if ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE && ace.Mask&windowsTraverseAccess == windowsTraverseAccess &&
			windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), sid) {
			return true
		}
	}
	return false
}

// windowsToolsCapability is in every sandbox token. Installers such as
// Node.js give their Program Files directory a protected DACL without ALL
// APPLICATION PACKAGES, which hides the tool from every AppContainer. Solomon
// grants this capability read and execute on such directories of the sandbox
// PATH, once and permanently; directories that AppContainers can already read
// are left untouched.
const windowsToolsCapability = "S-1-15-3-1024-1909951019-2843197927-650724332-4180272077-3692488306-2312890382-2364062157-1738207124"

var toolsGranted sync.Map

func toolsCapabilitySID() (*windows.SID, error) {
	return windows.StringToSid(windowsToolsCapability)
}

func grantWindowsToolDirs(dirs []string) {
	sid, err := toolsCapabilitySID()
	if err != nil {
		return
	}
	packages, err := windows.StringToSid("S-1-15-2-1")
	if err != nil {
		return
	}
	read := windows.ACCESS_MASK(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	dirs = append(dirs, windowsLinkTargetDirs(dirs)...)
	// Runtimes resolve their own location (node realpath, Python sys.prefix)
	// and need to inspect every directory above the installation.
	grantWindowsAncestors(dirs, "")
	for _, dir := range dirs {
		key := filepath.Clean(dir)
		if _, done := toolsGranted.Load(key); done {
			continue
		}
		toolsGranted.Store(key, true)
		descriptor, err := windows.GetNamedSecurityInfo(key, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			continue
		}
		acl, _, err := descriptor.DACL()
		if err != nil || acl == nil || aclAllows(acl, packages, read) || aclAllows(acl, sid, read) {
			continue
		}
		if err := containerACL(key, sid, windows.GRANT_ACCESS, read, true); err != nil {
			logging.Diagnostic("sandbox tool directory grant skipped", map[string]any{"path": key, "error": err.Error()})
		}
	}
}

// windowsLinkTargetDirs returns the directories that symbolic links in the
// tool directories point to, such as WinGet Links into WinGet Packages: the
// sandbox needs to read the target to run it.
func windowsLinkTargetDirs(dirs []string) []string {
	allowed := windowsToolDirFilter()
	var targets []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if _, done := toolsGranted.Load(filepath.Clean(dir)); done {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			target, err := filepath.EvalSymlinks(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			parent := filepath.Dir(target)
			if key := strings.ToLower(parent); !seen[key] && allowed(parent) {
				seen[key] = true
				targets = append(targets, parent)
			}
		}
	}
	return targets
}

func aclAllows(acl *windows.ACL, sid *windows.SID, access windows.ACCESS_MASK) bool {
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return false
		}
		if ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE && ace.Header.AceFlags&windows.INHERIT_ONLY_ACE == 0 &&
			windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), sid) && mappedFileAccess(ace.Mask)&access == access {
			return true
		}
	}
	return false
}

// mappedFileAccess expands generic rights the way NTFS does for files.
func mappedFileAccess(mask windows.ACCESS_MASK) windows.ACCESS_MASK {
	if mask&windows.GENERIC_ALL != 0 {
		mask |= windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff
	}
	if mask&windows.GENERIC_READ != 0 {
		mask |= windows.FILE_GENERIC_READ
	}
	if mask&windows.GENERIC_EXECUTE != 0 {
		mask |= windows.FILE_GENERIC_EXECUTE
	}
	if mask&windows.GENERIC_WRITE != 0 {
		mask |= windows.FILE_GENERIC_WRITE
	}
	return mask
}
