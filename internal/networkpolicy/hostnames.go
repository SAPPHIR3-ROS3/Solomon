package networkpolicy

import (
	"sync"
	"time"
)

const (
	hostnameLifetime        = 10 * time.Minute
	missingHostnameLifetime = time.Minute
)

type resolvedHostname struct {
	name    string
	expires time.Time
}

var resolvedHostnames sync.Map

func knownHostname(device LinkDevice) (string, bool) {
	value, found := resolvedHostnames.Load([2]string{device.MAC, device.IP})
	if !found || time.Now().After(value.(resolvedHostname).expires) {
		return "", false
	}
	return value.(resolvedHostname).name, true
}

func rememberHostname(device LinkDevice) {
	lifetime := hostnameLifetime
	if device.Hostname == "" {
		lifetime = missingHostnameLifetime
	}
	resolvedHostnames.Store([2]string{device.MAC, device.IP}, resolvedHostname{device.Hostname, time.Now().Add(lifetime)})
}
