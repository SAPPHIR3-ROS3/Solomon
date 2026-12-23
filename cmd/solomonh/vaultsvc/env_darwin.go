package vaultsvc

import (
	"slices"
	"strings"
)

// loaderSafe removes from env what would load foreign code into the daemon.
// The hardened runtime ignores these variables as well.
func loaderSafe(_ string, env []string) []string {
	return slices.DeleteFunc(env, func(entry string) bool { return strings.HasPrefix(entry, "DYLD_") })
}
