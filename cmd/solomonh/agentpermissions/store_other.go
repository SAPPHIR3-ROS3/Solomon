//go:build !linux && !darwin && !windows

package agentpermissions

import (
	"fmt"
	"os"
)

func IsAdministrator() bool { return false }

func InstalledHelper() (string, error) {
	return "", fmt.Errorf("Agent Permissions helper is unavailable on this system")
}

func readProtected() ([]byte, error) { return nil, os.ErrNotExist }

func updateProtected(func() ([]byte, error)) error {
	return fmt.Errorf("protected storage is unavailable on this system")
}

func readLocalTestMarker(string) ([]byte, error) { return nil, os.ErrNotExist }
