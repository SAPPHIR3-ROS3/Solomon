package isolation

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ownNewFiles(token windows.Token) error {
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	owner := struct{ sid *windows.SID }{user.User.Sid}
	return windows.SetTokenInformation(token, windows.TokenOwner, (*byte)(unsafe.Pointer(&owner)), uint32(unsafe.Sizeof(owner)))
}

func administratorRepositories(dir string) []string {
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil
	}
	if member, err := windows.Token(0).IsMember(administrators); err != nil || !member {
		return nil
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	dir, err = longWindowsPath(dir)
	if err != nil {
		return nil
	}
	var repositories []string
	add := func(path string) {
		if administratorRepository(path) {
			repositories = append(repositories, path)
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() {
			add(filepath.Join(dir, entry.Name()))
		}
	}
	for {
		add(dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return repositories
		}
		dir = parent
	}
}

func administratorRepository(path string) bool {
	metadata := filepath.Join(path, ".git")
	if _, err := os.Lstat(metadata); err != nil {
		return false
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	administrators := false
	for _, target := range []string{path, metadata} {
		descriptor, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			return false
		}
		owner, _, err := descriptor.Owner()
		if err != nil || owner == nil {
			return false
		}
		if owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			administrators = true
		} else if !owner.Equals(user.User.Sid) {
			return false
		}
	}
	return administrators
}
