package webaccess

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

const addressTimeout = 500 * time.Millisecond

var (
	sshOverridePattern    = regexp.MustCompile("(?i:(?:^|\\s)-\\w*o\\s*(?:hostname|include))|(?:^|\\s)-\\w*F")
	sshEnvironmentPattern = regexp.MustCompile("(?i)sshcommand|git_ssh|rsync_rsh")
	sshProxyPattern       = regexp.MustCompile("(?i:(?:^|\\s)-\\w*o\\s*proxy)|(?:^|\\s)-\\w*J")
	sshTools              = []string{"ssh", "mosh", "sftp", "scp", "rsync", "git"}
)

type sshCall struct {
	host       string
	overridden bool
	proxied    bool
}

func newSSHCall(command, host string, segment []string) sshCall {
	line := strings.Join(segment, " ")
	return sshCall{
		host:       host,
		overridden: sshOverridePattern.MatchString(line) || sshEnvironmentPattern.MatchString(command),
		proxied:    sshProxyPattern.MatchString(line),
	}
}

func (c sshCall) merge(other sshCall) sshCall {
	c.overridden = c.overridden || other.overridden || c.host != other.host
	c.proxied = c.proxied || other.proxied
	return c
}

func (n shellNetwork) address(ctx context.Context, link string) string {
	parsed, err := url.Parse(link)
	if err != nil || isAddress(parsed.Hostname()) {
		return ""
	}
	call, usesSSH := n.SSH[link]
	if !usesSSH {
		return lookupShortName(ctx, parsed.Hostname())
	}
	if call.overridden {
		return ""
	}
	target := ReadSSHTarget(call.host, sshConfigs()...)
	target.Proxied = target.Proxied || call.proxied
	return targetAddress(ctx, call.host, target)
}

func targetAddress(ctx context.Context, host string, target SSHTarget) string {
	if target.Unknown {
		return ""
	}
	if target.HostName == "" || strings.EqualFold(target.HostName, host) || target.HostName == "%h" {
		if target.Proxied {
			return ""
		}
		return lookupShortName(ctx, host)
	}
	if strings.Contains(target.HostName, "%") {
		name := strings.ReplaceAll(target.HostName, "%h", host)
		if strings.Contains(name, "%") {
			return ""
		}
		return name
	}
	if target.Proxied || isAddress(target.HostName) {
		return target.HostName
	}
	if found := lookupAddress(ctx, target.HostName); found != "" {
		return found
	}
	return target.HostName
}

func lookupShortName(ctx context.Context, host string) string {
	if strings.Contains(host, ".") {
		return ""
	}
	return lookupAddress(ctx, host)
}

func lookupAddress(ctx context.Context, host string) string {
	ctx, cancel := context.WithTimeout(ctx, addressTimeout)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addresses) == 0 {
		return ""
	}
	return addresses[0].Unmap().String()
}

func isAddress(host string) bool {
	_, err := netip.ParseAddr(host)
	return err == nil
}

func sshConfigs() []string {
	var configs []string
	if home := userHome(); home != "" {
		configs = append(configs, filepath.Join(home, ".ssh", "config"))
	}
	system := "/etc/ssh/ssh_config"
	if runtime.GOOS == "windows" {
		system = filepath.Join(os.Getenv("ProgramData"), "ssh", "ssh_config")
	}
	return append(configs, system)
}

func userHome() string {
	account, err := user.Current()
	if err != nil {
		return ""
	}
	return account.HomeDir
}

func usesSSHConfig(program string) bool {
	return slices.Contains(sshTools, program)
}
