//go:build windows

package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"golang.org/x/sys/windows"
)

func TestVaultLockDirRefusesRedirection(t *testing.T) {
	// The service gets long paths from the registry; TEMP may hold a short one
	// (C:\Users\RUNNER~1), which would look like a redirection.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := vaultsvc.LockDirForTest(real)
	if err != nil {
		t.Fatalf("plain directory refused: %v", err)
	}
	// While locked, the directory cannot be renamed away and replaced.
	if err := os.Rename(real, filepath.Join(base, "moved")); err == nil {
		t.Fatal("locked directory was renamed")
	}
	release()

	junction := filepath.Join(base, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, real).CombinedOutput(); err != nil {
		t.Skipf("mklink /J unavailable: %v %s", err, out)
	}
	if release, err := vaultsvc.LockDirForTest(junction); err == nil {
		release()
		t.Fatal("junction accepted as the final component")
	}
	inner := filepath.Join(real, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	if release, err := vaultsvc.LockDirForTest(filepath.Join(junction, "inner")); err == nil {
		release()
		t.Fatal("path through a junction accepted")
	}
}

func TestVaultEnvironmentBlockLastValueWins(t *testing.T) {
	block, err := vaultsvc.EnvironmentBlockForTest([]string{"SOLOMON_BINARY=C:\\a.exe", "Path=x", "solomon_binary=C:\\b.exe"})
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	var current []uint16
	for index := 0; ; index++ {
		unit := *(*uint16)(unsafe.Add(unsafe.Pointer(block), 2*index))
		if unit != 0 {
			current = append(current, unit)
			continue
		}
		if len(current) == 0 {
			break
		}
		entries = append(entries, windows.UTF16ToString(current))
		current = nil
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %v", entries)
	}
	for _, entry := range entries {
		if entry == `SOLOMON_BINARY=C:\a.exe` {
			t.Fatalf("earlier value kept: %v", entries)
		}
	}
}

func TestVaultSensitiveLocations(t *testing.T) {
	roots := []string{`C:\Windows`, `C:\Program Files`}
	for _, path := range []string{`C:\`, `C:\Windows`, `c:\windows\system32\x`, `C:\Program Files\Solomon`} {
		if !vaultsvc.SensitiveForTest(path, roots) {
			t.Errorf("%s not refused", path)
		}
	}
	for _, path := range []string{`C:\Users\me\.solomon`, `C:\WindowsApps2\x`, `C:\Program Files2`} {
		if vaultsvc.SensitiveForTest(path, roots) {
			t.Errorf("%s refused", path)
		}
	}
}
