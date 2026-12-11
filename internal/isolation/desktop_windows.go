package isolation

import (
	"fmt"
	"golang.org/x/sys/windows"
	"strings"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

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
	service := strings.HasPrefix(strings.ToLower(windows.UTF16ToString(name)), "service-")
	desktop, _, err := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	if desktop == 0 {
		if !service {
			return func() {}, nil
		}
		return nil, fmt.Errorf("get service desktop: %w", err)
	}
	if err := desktopACL(windows.Handle(station), sid, windows.GRANT_ACCESS, 0x323); err != nil {
		if !service {
			return func() {}, nil
		}
		return nil, err
	}
	cleanup := func() {
		_ = desktopACL(windows.Handle(desktop), sid, windows.REVOKE_ACCESS, 0)
		_ = desktopACL(windows.Handle(station), sid, windows.REVOKE_ACCESS, 0)
	}
	if err := desktopACL(windows.Handle(desktop), sid, windows.GRANT_ACCESS, 0xc3); err != nil {
		cleanup()
		if !service {
			return func() {}, nil
		}
		return nil, err
	}
	return cleanup, nil
}

func desktopACL(handle windows.Handle, sid *windows.SID, mode windows.ACCESS_MODE, access windows.ACCESS_MASK) error {
	aclMutex.Lock()
	defer aclMutex.Unlock()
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
