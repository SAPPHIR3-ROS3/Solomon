package agentpermissions

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const policyKey = `SOFTWARE\SolomonAgentPermissions`
const policyValue = "Policy"
const policyACL = "O:BAD:P(A;;KA;;;SY)(A;;KA;;;BA)(A;;KR;;;BU)"

func IsAdministrator() bool { return windows.GetCurrentProcessToken().IsElevated() }

func InstalledHelper() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	directory := filepath.Join(root, "Solomon")
	path := filepath.Join(directory, "solomonh.exe")
	for _, item := range []string{root, directory, path} {
		ptr, err := windows.UTF16PtrFromString(item)
		if err != nil {
			return "", err
		}
		flags, err := windows.GetFileAttributes(ptr)
		if err != nil {
			return "", err
		}
		if flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return "", fmt.Errorf("the installed helper path contains a reparse point")
		}
		if err := verifyHelperACL(item); err != nil {
			return "", err
		}
	}
	return path, nil
}

func verifyHelperACL(path string) error {
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil || !trustedWindowsOwner(owner) {
		return fmt.Errorf("%s must be owned by a trusted administrator principal", path)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("%s has no protected access list", path)
	}
	const writeAccess = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_ATTRIBUTES |
		windows.FILE_WRITE_EA | 0x40 | windows.WRITE_DAC | windows.WRITE_OWNER | windows.DELETE | windows.GENERIC_WRITE | windows.GENERIC_ALL
	for index := uint16(0); index < dacl.AceCount; index++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(index), &ace); err != nil {
			return err
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			(ace.Mask&writeAccess != 0 && !trustedWindowsOwner((*windows.SID)(unsafe.Pointer(&ace.SidStart)))) {
			return fmt.Errorf("%s permits writes outside the administrator boundary", path)
		}
	}
	return nil
}

func trustedWindowsOwner(sid *windows.SID) bool {
	return sid != nil && (sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) ||
		sid.IsWellKnown(windows.WinLocalSystemSid) ||
		sid.String() == "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464")
}

func readProtected() ([]byte, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, policyKey, registry.QUERY_VALUE|registry.WOW64_64KEY|windows.READ_CONTROL)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	defer key.Close()
	if err := verifyPolicyKey(key); err != nil {
		return nil, err
	}
	value, _, err := key.GetStringValue(policyValue)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if len(value) > 4096 {
		return nil, fmt.Errorf("Agent Permissions state is too large")
	}
	return []byte(value), err
}

func verifyPolicyKey(key registry.Key) error {
	security, err := windows.GetSecurityInfo(windows.Handle(key), windows.SE_REGISTRY_KEY, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	expected, err := windows.SecurityDescriptorFromString(policyACL)
	if err != nil {
		return err
	}
	// Windows can retain the auto-inherited flag on a protected DACL.
	// The flag records its history and does not change the access entries.
	actual := strings.Replace(security.String(), "D:PAI(", "D:P(", 1)
	if actual != expected.String() {
		return fmt.Errorf("Agent Permissions registry key has unexpected access controls")
	}
	return nil
}

func updateProtected(update func() ([]byte, error)) error {
	name, err := windows.UTF16PtrFromString(`Global\SolomonAgentPermissions`)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	defer windows.CloseHandle(mutex)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	status, err := windows.WaitForSingleObject(mutex, 5000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 && status != windows.WAIT_ABANDONED {
		return fmt.Errorf("Agent Permissions state is busy")
	}
	defer windows.ReleaseMutex(mutex)
	data, err := update()
	if err != nil || data == nil {
		return err
	}
	key, existed, err := registry.CreateKey(registry.LOCAL_MACHINE, policyKey, registry.SET_VALUE|registry.WOW64_64KEY|windows.WRITE_DAC|windows.WRITE_OWNER|windows.READ_CONTROL)
	if err != nil {
		return err
	}
	defer key.Close()
	if !existed {
		descriptor, err := windows.SecurityDescriptorFromString(policyACL)
		if err != nil {
			return err
		}
		owner, _, err := descriptor.Owner()
		if err != nil {
			return err
		}
		dacl, _, err := descriptor.DACL()
		if err != nil {
			return err
		}
		if err := windows.SetSecurityInfo(windows.Handle(key), windows.SE_REGISTRY_KEY, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, owner, nil, dacl, nil); err != nil {
			return err
		}
	}
	if err := verifyPolicyKey(key); err != nil {
		return err
	}
	return key.SetStringValue(policyValue, string(data))
}

func readLocalTestMarker(path string) ([]byte, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	flags, err := windows.GetFileAttributes(ptr)
	if err != nil {
		return nil, err
	}
	if flags&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		return nil, fmt.Errorf("unsafe local helper test marker")
	}
	if err := verifyHelperACL(path); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	marker, err := io.ReadAll(io.LimitReader(file, 129))
	if len(marker) > 128 {
		return nil, fmt.Errorf("local helper test marker is too large")
	}
	return marker, err
}
