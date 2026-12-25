package webbridge

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
)

func chatPort(policy context.Context, target *url.URL) func(context.Context, string, string) (net.Conn, error) {
	port, err := strconv.Atoi(target.Port())
	if err != nil {
		port = 80
		if target.Scheme == "https" || target.Scheme == "wss" {
			port = 443
		}
	}
	return portrelay.From(policy).Dialer(target.Hostname(), port)
}

func (p *interceptProxy) roundTrip(request *http.Request) (*http.Response, error) {
	dial := chatPort(p.policy, request.URL)
	if dial == nil {
		return networkhttp.DefaultClient.Transport.RoundTrip(request)
	}
	transport := &http.Transport{DialContext: dial, DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	return transport.RoundTrip(request)
}
