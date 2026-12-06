package agentpermissions

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"strings"
)

const LocalTestHelperVersion = "local-permission-test"

func IsLocalTestHelper(path string) bool {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return false
	}
	installed, err := InstalledHelper()
	if err != nil || installed != path {
		return false
	}
	marker, err := readLocalTestMarker(installed + ".test-sha256")
	if err != nil || !validDigest(strings.TrimSpace(string(marker))) {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return false
	}
	return hex.EncodeToString(hash.Sum(nil)) == strings.TrimSpace(string(marker))
}
