package updater

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// macMarkerName is the installation record on macOS. A desktop that holds this
// name in its binary finds the CLI through the record.
const macMarkerName = ".solomon-desktop.install.json"

// DesktopMarkerPath is the installation record of the desktop: which release
// it is and which CLI it uses. On macOS it lies next to the bundle, because a
// file added to a signed bundle breaks its signature.
func DesktopMarkerPath(target string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(filepath.Dir(desktopBundle(target)), macMarkerName)
	}
	return target + ".install.json"
}

// DesktopCLI returns the CLI recorded for the desktop, or "".
func DesktopCLI(target string) string { return readDesktopMarker(target).CLI }

func desktopBundle(target string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(target)))
}

func readDesktopMarker(target string) (recorded desktopInstallation) {
	if data, err := os.ReadFile(DesktopMarkerPath(target)); err == nil {
		_ = json.Unmarshal(data, &recorded)
	}
	return recorded
}

// sealDesktop removes from a macOS bundle the files that Solomon used to add:
// the record and the link to the CLI. Desktops before the record moved out
// find the CLI only through the link and keep it.
func sealDesktop(target string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	binary, err := os.ReadFile(target)
	if err != nil || !bytes.Contains(binary, []byte(macMarkerName)) {
		return err
	}
	inside := target + ".install.json"
	if _, err := os.Lstat(inside); err == nil {
		if err := os.Rename(inside, DesktopMarkerPath(target)); err != nil {
			return err
		}
	}
	if err := os.Remove(desktopCLILink(target)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func desktopCLILink(target string) string { return filepath.Join(filepath.Dir(target), "solomon") }
