package config

import (
	"os/user"
	"runtime"
	"strings"
)

// ResolveUserName uses the OS account when no display name has been saved.
func ResolveUserName(saved string) string {
	if name := strings.TrimSpace(saved); name != "" {
		return name
	}
	account, err := user.Current()
	if err != nil {
		return ""
	}
	name := account.Username
	if runtime.GOOS == "windows" {
		name = name[strings.LastIndexByte(name, '\\')+1:]
	}
	return strings.TrimSpace(name)
}
