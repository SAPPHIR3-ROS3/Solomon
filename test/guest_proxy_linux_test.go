package test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
)

func TestGuestsBehindALocalProxyAreRefused(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var own net.IP
	for _, address := range addresses {
		if prefix, ok := address.(*net.IPNet); ok && prefix.IP.To4() != nil && !prefix.IP.IsLoopback() {
			own = prefix.IP
			break
		}
	}
	if own == nil {
		t.Skip("needs an address besides loopback")
	}
	daemon := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.AllowNetworkRequest(w, r) {
			_, _ = io.WriteString(w, "allowed")
		}
	}))
	daemon.Config.ConnContext = guest.ConnContext
	daemon.Start()
	defer daemon.Close()
	target, err := url.Parse(daemon.URL)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(own.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httptest.Server{Listener: listener, Config: &http.Server{Handler: httputil.NewSingleHostReverseProxy(target)}}
	proxy.Start()
	defer proxy.Close()

	response, err := http.Get(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "allowed" {
		t.Fatalf("program of the user: %d %s", response.StatusCode, body)
	}
	command, output := guestClient(t, proxy.URL)
	if err := command.Run(); err != nil || !strings.Contains(output.String(), "status 403: "+guest.ErrRefused.Error()) {
		t.Fatalf("virtual machine: %v %s", err, output)
	}

	desktop := httptest.NewServer(server.DesktopProxy())
	defer desktop.Close()
	command, output = guestClient(t, desktop.URL+"/health")
	if err := command.Run(); err != nil || !strings.Contains(output.String(), "status 403: "+guest.ErrRefused.Error()) {
		t.Fatalf("virtual machine through the desktop gateway: %v %s", err, output)
	}
}
