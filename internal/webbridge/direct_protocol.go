package webbridge

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type directApprovedKey struct{}

var directProtocolPattern = regexp.MustCompile(`(?i)(?:^|[\s;&|()])(?:(?:[a-z]:)?[^\s;&|()]*[/\\])?(ping6?|tracert|traceroute6?|tracepath|mtr|pathping|nslookup|dig|drill|whois|nc|ncat|netcat|socat|telnet|ftp|tftp|psql|mysql|mariadb|redis-cli|mongosh|mongo|sqlcmd|nmap|nping|arping|ntpdate|sntp|ldapsearch|ldapwhoami|smbclient|rpcclient|snmpget|snmpwalk|iperf3?|mosquitto_pub|mosquitto_sub|test-netconnection|test-connection|resolve-dnsname)(?:\.exe)?(?:\s+([^\s;&|()]+))?`)

func WithDirectApproved(ctx context.Context) context.Context {
	return context.WithValue(ctx, directApprovedKey{}, true)
}

func DirectApproved(ctx context.Context) bool {
	ok, _ := ctx.Value(directApprovedKey{}).(bool)
	return ok
}

func CheckDirectProtocols(ctx context.Context, command string) (bool, error) {
	if !webaccess.Managed(ctx) {
		return false, nil
	}
	matches := directProtocolPattern.FindAllStringSubmatch(command, -1)
	if len(matches) == 0 {
		return false, nil
	}
	if webaccess.Open(ctx) {
		return true, nil
	}
	seen := map[string]bool{}
	for _, match := range matches {
		tool := strings.ToLower(strings.TrimSpace(match[1]))
		target := ""
		if len(match) > 2 {
			target = strings.Trim(strings.TrimSpace(match[2]), `"'`)
		}
		if strings.HasPrefix(target, "-") {
			target = ""
		}
		key := tool + "/" + target
		if seen[key] {
			continue
		}
		seen[key] = true
		u := "direct://" + url.PathEscape(tool)
		if target != "" {
			u += "/" + url.PathEscape(target)
		}
		err := webaccess.Check(ctx, webaccess.Request{
			Method: "DIRECT (non-proxy protocol)",
			URL:    u,
		})
		if err != nil {
			return false, err
		}
	}
	return true, nil
}
