package networkhealth

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

type target struct {
	host    string
	port    string
	address *url.URL
	sidecar bool
}

var publicHosts = []string{
	"anthropic.com", "chatgpt.com", "cursor.com", "cursor.sh", "deepseek.com", "googleapis.com",
	"groq.com", "mistral.ai", "openai.com", "openrouter.ai", "x.ai",
	"solomon-reports.sapphir3ros3.workers.dev",
}

var localSuffixes = []string{".local", ".localhost", ".lan", ".home", ".internal", ".home.arpa", ".ts.net"}

var sidecarLookup = regexp.MustCompile(`(?:ENOTFOUND|EAI_AGAIN|cannot reach) ([A-Za-z0-9.-]+\.[A-Za-z0-9-]+)`)

func failureTarget(err error, hostKey string) (target, bool) {
	if err == nil {
		return target{}, false
	}
	found := target{host: hostKey, port: "443"}
	if host, port, splitErr := net.SplitHostPort(hostKey); splitErr == nil {
		found.host, found.port = host, port
	}
	address := &url.URL{Scheme: "https", Host: hostKey}
	var request *url.Error
	if errors.As(err, &request) {
		if parsed, parseErr := url.Parse(request.URL); parseErr == nil && parsed.Hostname() != "" {
			address = parsed
			found.host, found.port = parsed.Hostname(), parsed.Port()
			if found.port == "" {
				found.port = "443"
				if parsed.Scheme == "http" {
					found.port = "80"
				}
			}
		}
	}
	var lookup *net.DNSError
	var dial *net.OpError
	switch match := sidecarLookup.FindStringSubmatch(err.Error()); {
	case errors.As(err, &lookup):
	case errors.As(err, &dial) && (dial.Op == "dial" || dial.Op == "proxyconnect"):
	case match != nil:
		found = target{host: match[1], port: "443", sidecar: true}
		address = &url.URL{Scheme: "https", Host: match[1]}
	default:
		return target{}, false
	}
	found.host = strings.ToLower(strings.TrimSuffix(found.host, "."))
	if !remoteHost(found.host) {
		return target{}, false
	}
	found.address = address
	return found, true
}

func remoteHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil || !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

func knownPublicHost(host string) bool {
	for _, known := range publicHosts {
		if host == known || strings.HasSuffix(host, "."+known) {
			return true
		}
	}
	return false
}
