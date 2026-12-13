package isolation

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/gofrs/flock"
	"golang.org/x/sys/windows"
)

var aclMutex sync.Mutex

func containerACL(path string, sid *windows.SID, mode windows.ACCESS_MODE, access windows.ACCESS_MASK, inherit bool) error {
	aclMutex.Lock()
	defer aclMutex.Unlock()
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	inheritance := uint32(windows.NO_INHERITANCE)
	if inherit {
		inheritance = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
	}
	updated, err := aclWithContainerEntry(acl, sid, mode, access, inheritance)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, updated, nil)
}

func aclWithContainerEntry(acl *windows.ACL, sid *windows.SID, mode windows.ACCESS_MODE, access windows.ACCESS_MASK, inheritance uint32) (*windows.ACL, error) {
	entry := windows.EXPLICIT_ACCESS{
		AccessPermissions: access,
		AccessMode:        mode,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}
	return windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{entry}, acl)
}

const privateFilesDeny = 0x1f01ff &^ windows.FILE_TRAVERSE

// This capability is used only for denial. No Solomon ACL grants it access.
func protectWindowsSolomonHome(ctx context.Context, path string) (*windows.SID, error) {
	sid, err := windows.StringToSid("S-1-15-3-1024-1069717802-3771164763-3703366666-1070556821-1411306676-1916118109-3824884787-284483527")
	if err != nil {
		return nil, err
	}
	state := filepath.Join(path, "run")
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, err
	}
	marker := filepath.Join(state, "appcontainer-private-acl-v1")
	lock := flock.New(marker + ".lock")
	defer lock.Close()
	if locked, err := lock.TryLockContext(ctx, 50*time.Millisecond); !locked || err != nil {
		if err == nil {
			err = ctx.Err()
		}
		return nil, err
	}
	_, applied := os.Stat(marker)
	if applied != nil && !os.IsNotExist(applied) {
		return nil, applied
	}
	aclMutex.Lock()
	defer aclMutex.Unlock()
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return nil, err
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return nil, err
	}
	if acl == nil {
		return nil, windows.ERROR_INVALID_ACL
	}
	if applied == nil && control&windows.SE_DACL_PROTECTED != 0 {
		for i := uint32(0); i < uint32(acl.AceCount); i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if err := windows.GetAce(acl, i, &ace); err != nil {
				return nil, err
			}
			if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE &&
				ace.Header.AceFlags == windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE &&
				ace.Mask == privateFilesDeny && windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), sid) {
				return sid, nil
			}
		}
	}
	updated, err := aclWithContainerEntry(acl, sid, windows.DENY_ACCESS, privateFilesDeny, windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT)
	if err != nil {
		return nil, err
	}
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, updated, nil)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		return nil, err
	}
	return sid, nil
}
