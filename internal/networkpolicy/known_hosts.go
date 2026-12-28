package networkpolicy

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gofrs/flock"
)

func normalizeHostname(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(host), "[]"), "."))
}

func (p Policy) KnownHostname(host string) bool {
	name := normalizeHostname(host)
	if name == "" {
		return false
	}
	if net.ParseIP(name) != nil || !strings.Contains(name, ".") {
		return true
	}
	if strings.HasSuffix(name, ".localhost") || strings.HasSuffix(name, ".ts.net") {
		return true
	}
	if machine, err := os.Hostname(); err == nil {
		machine = normalizeHostname(machine)
		if machine != "" && (name == machine || name == machine+".local") {
			return true
		}
	}
	return slices.Contains(p.AllowedHosts, name)
}

func SetHostname(host string, allowed bool) error {
	name := normalizeHostname(host)
	if name == "" || net.ParseIP(name) != nil || strings.ContainsAny(strings.TrimSpace(host), " ,/\\:@?#*\r\n\t") {
		return fmt.Errorf("invalid host name %q: use a name such as solomon.example.com", host)
	}
	path, err := policyPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	p, err := Read()
	if err != nil {
		return err
	}
	index := slices.Index(p.AllowedHosts, name)
	switch {
	case allowed && index < 0:
		p.AllowedHosts = append(p.AllowedHosts, name)
		slices.Sort(p.AllowedHosts)
	case !allowed && index >= 0:
		p.AllowedHosts = slices.Delete(p.AllowedHosts, index, index+1)
	case !allowed:
		return errors.New("host name is not in the allowed list: " + name)
	default:
		return nil
	}
	return writePolicy(path, p)
}
