package vaultsvc

import (
	"fmt"
	"strings"
)

// manifestAllows reports whether digest is a Solomon CLI binary of release
// tag for goos/goarch in a verified checksum manifest. The daemon runs from
// the CLI binary, in either install layout.
func manifestAllows(manifest []byte, tag, goos, goarch, digest string) bool {
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	allowed := map[string]bool{}
	for _, name := range []string{"solomon", "solomon-standalone"} {
		allowed[fmt.Sprintf("%s-%s-%s-%s%s", name, tag, goos, goarch, suffix)] = true
	}
	digest = strings.ToLower(digest)
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if strings.ToLower(fields[0]) == digest && allowed[strings.TrimPrefix(fields[1], "*")] {
			return true
		}
	}
	return false
}
