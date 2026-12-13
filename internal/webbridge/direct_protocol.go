package webbridge

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type directApprovedKey struct{}

var directProtocolPattern = regexp.MustCompile(`(?i)(?:^|[\s;&|()])(?:(?:[a-z]:)?[^\s;&|()]*[/\\])?(ping|tracert|traceroute|nslookup|dig|nc|ncat|netcat|telnet|ftp|tftp|psql|mysql|redis-cli|mongosh)(?:\.exe)?(?:\s+([^\s;&|()]+))?`)

func WithDirectApproved(ctx context.Context) context.Context {
	return context.WithValue(ctx, directApprovedKey{}, true)
}

func DirectApproved(ctx context.Context) bool {
	ok, _ := ctx.Value(directApprovedKey{}).(bool)
	return ok
}

func CheckDirectProtocols(ctx context.Context, command string) (bool, error) {
	if !webaccess.Managed(ctx) || webaccess.Open(ctx) {
		return false, nil
	}
	matches := directProtocolPattern.FindAllStringSubmatch(command, -1)
	if len(matches) == 0 {
		return false, nil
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
