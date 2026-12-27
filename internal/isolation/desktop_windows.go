package isolation

import (
	"fmt"
	"golang.org/x/sys/windows"
	"strings"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

const (
	stationAccess = 0x323
	desktopAccess = 0xc3
)

// allowServiceDesktop lets a container use the desktop of this process, needed
// by PowerShell. The desktop of a signed-in user already admits every
// container and must stay as it is: an entry left there by a process that was
// killed keeps the sandbox of Chrome and Edge from starting.
func allowServiceDesktop(sid *windows.SID) (func(), error) {
	station, _, err := user32.NewProc("GetProcessWindowStation").Call()
	if station == 0 {
		return nil, fmt.Errorf("get process window station: %w", err)
	}
	name := make([]uint16, 256)
	var size uint32
	ok, _, err := user32.NewProc("GetUserObjectInformationW").Call(station, 2, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)*2), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return nil, fmt.Errorf("get window station name: %w", err)
	}
	stationName := windows.UTF16ToString(name)
	service := strings.HasPrefix(strings.ToLower(stationName), "service-")
	desktop, _, err := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	if desktop == 0 {
		if !service {
			return func() {}, nil
		}
		return nil, fmt.Errorf("get service desktop: %w", err)
	}
	if admitsContainers(windows.Handle(station), stationAccess) && admitsContainers(windows.Handle(desktop), desktopAccess) {
		return func() {}, nil
	}
	if err := desktopACL(windows.Handle(station), stationName, sid, windows.GRANT_ACCESS, stationAccess); err != nil {
		if !service {
			return func() {}, nil
		}
		return nil, err
	}
	cleanup := func() {
		_ = desktopACL(windows.Handle(desktop), stationName, sid, windows.REVOKE_ACCESS, 0)
		_ = desktopACL(windows.Handle(station), stationName, sid, windows.REVOKE_ACCESS, 0)
	}
	if err := desktopACL(windows.Handle(desktop), stationName, sid, windows.GRANT_ACCESS, desktopAccess); err != nil {
		cleanup()
		if !service {
			return func() {}, nil
		}
		return nil, err
	}
	return cleanup, nil
}

// admitsContainers reports whether handle grants access to every container.
func admitsContainers(handle windows.Handle, access windows.ACCESS_MASK) bool {
	packages, err := windows.CreateWellKnownSid(windows.WinBuiltinAnyPackageSid)
	if err != nil {
		return false
	}
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	acl, _, err := descriptor.DACL()
	if err != nil || acl == nil {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil {
			return false
		}
		if ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE && ace.Header.AceFlags&windows.INHERIT_ONLY_ACE == 0 &&
			ace.Mask&access == access && windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), packages) {
			return true
		}
	}
	return false
}

func desktopACL(handle windows.Handle, station string, sid *windows.SID, mode windows.ACCESS_MODE, access windows.ACCESS_MASK) error {
	aclMutex.Lock()
	defer aclMutex.Unlock()
	defer lockPermissions("window station " + station)()
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	entries := []windows.EXPLICIT_ACCESS{{AccessPermissions: access, AccessMode: mode, Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(sid)}}}
	updated, err := windows.ACLFromEntries(entries, acl)
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(handle, windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, updated, nil)
}
