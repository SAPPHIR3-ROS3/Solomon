package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func TestWidgetsNeedAnIntentAndDeclaredEndpoints(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	create := func(details widgets.Details) (widgets.Widget, error) {
		return widgets.CreatePage(widgetTestProject, "chat-1", details, widgetTestPage, time.Now())
	}
	for want, details := range map[string]widgets.Details{
		"widget needs an intent":          {Title: "No intent"},
		"example.com/a\" needs an intent": {Intent: "x", Network: []widgets.Endpoint{{URL: "https://example.com/a"}}},
		"http or https URL":               {Intent: "x", Network: []widgets.Endpoint{{URL: "ftp://example.com/", Intent: "x"}}},
		"without credentials":             {Intent: "x", Network: []widgets.Endpoint{{URL: "https://a:b@example.com/", Intent: "x"}}},
		"must not have a query":           {Intent: "x", Network: []widgets.Endpoint{{URL: "https://example.com/?a=1", Intent: "x"}}},
		"only as its last path segment":   {Intent: "x", Network: []widgets.Endpoint{{URL: "https://*.example.com/", Intent: "x"}}},
		"ambiguous path":                  {Intent: "x", Network: []widgets.Endpoint{{URL: "https://example.com/a/../b", Intent: "x"}}},
		"at most 20 network endpoints":    {Intent: "x", Network: make([]widgets.Endpoint, 21)},
		"intent is longer":                {Intent: strings.Repeat("a", 301)},
	} {
		if _, err := create(details); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
	image := writeWidgetTestImage(t, t.TempDir(), "fox.png")
	if _, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Intent: "x", Network: []widgets.Endpoint{{URL: "https://example.com", Intent: "x"}}}, []string{image}, time.Now()); err == nil || !strings.Contains(err.Error(), "only HTML widgets") {
		t.Errorf("expected galleries to have no network, got %v", err)
	}

	widget, err := create(widgets.Details{Intent: " Follow \n builds ", Network: []widgets.Endpoint{{URL: "https://API.example.com/builds", Intent: "Read builds"}, {URL: "https://example.com/files/*", Intent: "Read files"}}})
	if err != nil {
		t.Fatal(err)
	}
	if widget, err = widgets.Get(widgetTestProject, "chat-1", widget.ID); err != nil || widget.Intent != "Follow builds" || len(widget.Network) != 2 {
		t.Fatalf("unexpected stored widget %+v %v", widget, err)
	}
	for address, want := range map[string]bool{
		"https://api.example.com/builds":            true,
		"https://api.example.com:443/builds?p=2":    true,
		"https://example.com/files/a/b":             true,
		"http://api.example.com/builds":             false,
		"https://api.example.com:8443/builds":       false,
		"https://api.example.com/builds/1":          false,
		"https://example.com/files/../secret":       false,
		"https://example.com/files/%2e%2e/secret":   false,
		"https://example.com/files/%2e%2e%2fsecret": false,
		"https://example.com/filesystem":            false,
		"https://u@example.com/files/a":             false,
		"https://example.com.evil.test/files/a":     false,
	} {
		target, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if _, got := widget.EndpointFor(target); got != want {
			t.Errorf("EndpointFor(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestCreateWidgetToolStoresIntentAndNetwork(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	created, err := runImageTool(t, env, "createWidget", map[string]any{"html": widgetTestPage, "intent": "Follow builds", "network": []map[string]string{{"url": "https://example.com/builds", "intent": "Read builds"}}})
	if err != nil {
		t.Fatal(err)
	}
	chart := map[string]any{"intent": "Compare latency"}
	for name, value := range visualToolCases["createChart"] {
		chart[name] = value
	}
	if _, err := runImageTool(t, env, "createChart", chart); err != nil {
		t.Fatal(err)
	}
	list, err := widgets.List(widgetTestProject, "chat-1")
	if err != nil || len(list) != 2 {
		t.Fatalf("unexpected widgets %+v %v", list, err)
	}
	if list[0].ID != created["id"] || list[0].Intent != "Follow builds" || len(list[0].Network) != 1 || list[0].Network[0].Intent != "Read builds" || list[1].Intent != "Compare latency" {
		t.Fatalf("unexpected widgets %+v", list)
	}
}

func TestPublicAddressExcludesLocalNetworks(t *testing.T) {
	for address, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700:4700::1111": true, "::ffff:1.1.1.1": true,
		"127.0.0.1": false, "::1": false, "::ffff:127.0.0.1": false, "::7f00:1": false, "0.0.0.0": false, "10.0.0.1": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "100.64.0.1": false, "224.0.0.1": false, "255.255.255.255": false, "fe80::1": false, "fd00::1": false, "64:ff9b::7f00:1": false, "2002:7f00:1::": false,
	} {
		if got := networkhttp.PublicAddress(netip.MustParseAddr(address)); got != want {
			t.Errorf("PublicAddress(%s) = %v, want %v", address, got, want)
		}
	}
}

type widgetTestResponse struct {
	Status int
	Type   string
	Body   []byte
	Error  string
	Denied string
}

func TestWidgetsReadOnlyApprovedEndpoints(t *testing.T) {
	public := networkhttp.PublicAddress
	t.Cleanup(func() { networkhttp.PublicAddress = public })
	loopback := netip.MustParseAddr("127.0.0.1")
	networkhttp.PublicAddress = func(address netip.Addr) bool { return address.Unmap() == loopback }

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, "/secret", http.StatusFound)
		case "/large":
			_, _ = w.Write(make([]byte, 6<<20))
		default:
			if r.Method != http.MethodGet || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
				t.Errorf("unexpected upstream request %s %v", r.Method, r.Header)
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(r.URL.String()))
		}
	}))
	defer upstream.Close()
	daemon, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()

	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, daemon.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()}), &created)
	var chat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, daemon.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{}), &chat)
	send := func(method, address, origin string, body any) *http.Response {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(method, address, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", origin)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	chatURL := daemon.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + chat.ID
	webAccess := send(http.MethodPatch, chatURL+"/permissions", daemon.URL, map[string]string{"webAccess": "ask-new-links"})
	webAccess.Body.Close()
	if webAccess.StatusCode != http.StatusOK {
		t.Fatalf("set web access = %d", webAccess.StatusCode)
	}

	endpoints := []widgets.Endpoint{}
	for _, path := range []string{"/data", "/away", "/large", "/denied/*"} {
		endpoints = append(endpoints, widgets.Endpoint{URL: upstream.URL + path, Intent: "Read " + path})
	}
	endpoints = append(endpoints, widgets.Endpoint{URL: "http://[::1]:9/", Intent: "Read a local service"})
	widget, err := widgets.CreatePage(created.Project.ID, chat.ID, widgets.Details{Title: "Live", Intent: "Show data", Network: endpoints}, widgetTestPage, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	fetchURL := chatURL + "/widgets/" + widget.ID + "/fetch"
	read := func(address, action string) widgetTestResponse {
		t.Helper()
		result := make(chan widgetTestResponse, 1)
		go func() {
			var decoded widgetTestResponse
			decodeServerTestJSON(t, send(http.MethodPost, fetchURL, daemon.URL, map[string]string{"url": address}), &decoded)
			result <- decoded
		}()
		pendingURL := daemon.URL + "/__solomon/web-access/pending?" + url.Values{"project": {created.Project.ID}, "chat": {chat.ID}}.Encode()
		deadline := time.After(20 * time.Second)
		for {
			select {
			case decoded := <-result:
				if action != "" {
					t.Errorf("%s was not submitted for approval: %+v", address, decoded)
				}
				return decoded
			case <-deadline:
				t.Fatalf("no answer for %s", address)
			case <-time.After(20 * time.Millisecond):
			}
			var pending []struct{ ID, Intent, URL string }
			response, err := http.Get(pendingURL)
			if err != nil {
				t.Fatal(err)
			}
			decodeServerTestJSON(t, response, &pending)
			if len(pending) == 0 {
				continue
			}
			if action == "" {
				t.Fatalf("unexpected approval request %+v", pending)
			}
			if !strings.HasPrefix(pending[0].Intent, "Widget \"Live\": Read ") || pending[0].URL != address {
				t.Fatalf("unexpected approval request %+v", pending)
			}
			send(http.MethodPost, pendingURL, daemon.URL, map[string]string{"id": pending[0].ID, "action": action}).Body.Close()
			action = ""
			decoded := <-result
			return decoded
		}
	}

	for _, action := range []string{"link", ""} {
		if got := read(upstream.URL+"/data?a=1", action); got.Status != http.StatusOK || got.Type != "text/plain" || string(got.Body) != "/data?a=1" {
			t.Fatalf("unexpected response %+v", got)
		}
	}
	if got := read(upstream.URL+"/other", ""); !strings.Contains(got.Error, "not among the network endpoints") {
		t.Errorf("undeclared address = %+v", got)
	}
	if got := read(upstream.URL+"/away", "link"); !strings.Contains(got.Error, "/secret is not among the network endpoints") {
		t.Errorf("undeclared redirect = %+v", got)
	}
	if got := read(upstream.URL+"/large", "link"); !strings.Contains(got.Error, "larger than 5 MiB") {
		t.Errorf("large response = %+v", got)
	}
	if got := read(upstream.URL+"/denied/a", "deny"); got.Denied != upstream.URL+"/denied/*" || got.Status != 0 {
		t.Errorf("denied address = %+v", got)
	}
	if got := read("http://[::1]:9/", "link"); !strings.Contains(got.Error, "no reachable public address") {
		t.Errorf("local address = %+v", got)
	}
	for _, origin := range []string{"https://evil.example", "null"} {
		response := send(http.MethodPost, fetchURL, origin, map[string]string{"url": upstream.URL + "/data"})
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("fetch from %s = %d, want 403", origin, response.StatusCode)
		}
	}
	limited := false
	for range 60 {
		if got := read(upstream.URL+"/data?a=1", ""); strings.Contains(got.Error, "at most 60 requests a minute") {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("expected requests to be limited")
	}
}
