//go:build windows

package vaultsvc

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// vaultDirSDDL makes the vault directory readable only by the service.
const vaultDirSDDL = "O:SYD:P(A;OICI;FA;;;SY)"

// vaultDir resolves and secures <profile>\.solomon\vault for sid. The path
// comes from the registry, never from the caller. The returned release keeps
// the Solomon home and the vault directory open without delete sharing, so
// neither can be renamed or replaced by a junction while the request runs.
func vaultDir(sid string) (string, func(), error) {
	profile, err := profilePath(sid)
	if err != nil {
		return "", nil, err
	}
	home := filepath.Join(profile, ".solomon")
	if sensitive(home, systemRoots()) {
		return "", nil, fmt.Errorf("refusing vault location %s", home)
	}
	homeHandle, err := lockDir(home)
	if err != nil {
		return "", nil, fmt.Errorf("Solomon home %s: %w", home, err)
	}
	dir := filepath.Join(home, "vault")
	if err := createVaultDir(dir); err != nil {
		_ = windows.CloseHandle(homeHandle)
		return "", nil, err
	}
	dirHandle, err := lockDir(dir)
	if err == nil {
		err = verifyVaultDir(dirHandle)
	}
	if err != nil {
		if dirHandle != 0 {
			_ = windows.CloseHandle(dirHandle)
		}
		_ = windows.CloseHandle(homeHandle)
		return "", nil, fmt.Errorf("vault directory %s: %w (remove it to let Solomon recreate it)", dir, err)
	}
	return dir, func() {
		_ = windows.CloseHandle(dirHandle)
		_ = windows.CloseHandle(homeHandle)
	}, nil
}

func profilePath(sid string) (string, error) {
	if _, err := windows.StringToSid(sid); err != nil {
		return "", err
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\`+sid, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", fmt.Errorf("no profile for %s: %w", sid, err)
	}
	defer key.Close()
	value, _, err := key.GetStringValue("ProfileImagePath")
	if err != nil {
		return "", err
	}
	expanded, err := registry.ExpandString(value)
	if err != nil {
		return "", err
	}
	return filepath.Clean(expanded), nil
}

func systemRoots() []string {
	roots := []string{}
	if dir, err := windows.GetWindowsDirectory(); err == nil {
		roots = append(roots, dir)
	}
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramData} {
		if dir, err := windows.KnownFolderPath(folder, 0); err == nil {
			roots = append(roots, dir)
		}
	}
	return roots
}

func createVaultDir(dir string) error {
	descriptor, err := windows.SecurityDescriptorFromString(vaultDirSDDL)
	if err != nil {
		return err
	}
	attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(name, attributes); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("create vault directory %s: %w", dir, err)
	}
	return nil
}

// lockDir opens a directory without following a final reparse point and
// checks that its resolved path is the requested one, so no component of the
// path redirects elsewhere.
func lockDir(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		_ = windows.CloseHandle(h)
		return 0, fmt.Errorf("%s is not a plain directory", path)
	}
	final, err := finalPath(h)
	if err != nil || !strings.EqualFold(final, filepath.Clean(path)) {
		_ = windows.CloseHandle(h)
		return 0, fmt.Errorf("%s resolves to %q", path, final)
	}
	return h, nil
}

func finalPath(h windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", err
	}
	path := windows.UTF16ToString(buffer[:n])
	if rest, ok := strings.CutPrefix(path, `\\?\UNC\`); ok {
		return `\\` + rest, nil
	}
	return strings.TrimPrefix(path, `\\?\`), nil
}

// verifyVaultDir accepts only a directory the service created: owned by
// SYSTEM with the protected SYSTEM-only access list. A directory the user
// created in its place could expose the vault to that user.
func verifyVaultDir(h windows.Handle) error {
	descriptor, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	expected, err := windows.SecurityDescriptorFromString(vaultDirSDDL)
	if err != nil {
		return err
	}
	actual := strings.Replace(descriptor.String(), "D:PAI(", "D:P(", 1)
	if actual != expected.String() {
		return fmt.Errorf("unexpected owner or access list %s", actual)
	}
	return nil
}
