package darwin_test

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestDarwinPortChild(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--serve-child" {
			continue
		}
		listener, err := net.Listen(os.Args[i+1], os.Args[i+2])
		if err != nil {
			fmt.Println("listen-failed", err)
			os.Exit(2)
		}
		fmt.Println("listening")
		for {
			conn, err := listener.Accept()
			if err != nil {
				os.Exit(3)
			}
			_, _ = conn.Write([]byte("served"))
			_ = conn.Close()
		}
	}
}

type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}

func portContext(t *testing.T, root string, managed bool, access portrelay.Access) context.Context {
	ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	if managed {
		ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
			return fmt.Errorf("denied %s", req.URL)
		})
	}
	return portrelay.With(ctx, access)
}

func servePort(t *testing.T, managed bool, server *portrelay.Server, network, address string) *lockedBuffer {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ctx, cancel := context.WithCancel(portContext(t, root, managed, portrelay.Access{Server: server}))
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestDarwinPortChild$", "--", "--serve-child", network, address)
	cmd.Dir = root
	output := &lockedBuffer{}
	cmd.Stdout, cmd.Stderr = output, output
	closeSandbox, err := isolation.Prepare(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := isolation.Start(cmd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		closeSandbox()
	})
	for range 100 {
		if strings.Contains(output.String(), "listen") {
			return output
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no answer from the server: %s", output)
	return nil
}

func readPort(address string, port int) string {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(address, strconv.Itoa(port)), time.Second)
	if err != nil {
		return err.Error()
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	data := make([]byte, 16)
	n, _ := conn.Read(data)
	return "connected " + string(data[:n])
}

func requireHidden(t *testing.T, addresses []string, port int) {
	t.Helper()
	var dials sync.WaitGroup
	for _, address := range addresses {
		dials.Go(func() {
			if got := readPort(address, port); strings.HasPrefix(got, "connected") {
				t.Errorf("reachable from the network at %s: %s", address, got)
			}
		})
	}
	dials.Wait()
}

func networkAddresses(t *testing.T) []string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var result []string
	for _, iface := range interfaces {
		addresses, _ := iface.Addrs()
		for _, entry := range addresses {
			ip := entry.(*net.IPNet).IP
			switch {
			case ip.IsLoopback():
			case ip.To4() == nil && ip.IsLinkLocalUnicast():
				result = append(result, ip.String()+"%"+iface.Name)
			default:
				result = append(result, ip.String())
			}
		}
	}
	if len(result) == 0 {
		t.Skip("requires a network address")
	}
	return result
}

func freePort(t *testing.T) int {
	t.Helper()
	for range 100 {
		port := 10000 + rand.IntN(22000)
		if portIsFree("127.0.0.1", port) && portIsFree("::1", port) {
			return port
		}
	}
	t.Fatal("no free port")
	return 0
}

func portIsFree(host string, port int) bool {
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func openPort(t *testing.T) (*portrelay.Server, int) {
	t.Helper()
	port := freePort(t)
	server, err := portrelay.Open([]int{port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return server, port
}

func TestDarwinServedPortStaysLocal(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	addresses := networkAddresses(t)
	for _, managed := range []bool{false, true} {
		for _, test := range []struct{ network, host, reachable string }{
			{"tcp4", "127.0.0.1", "127.0.0.1"},
			{"tcp", "localhost", "127.0.0.1"},
			{"tcp6", "::1", "::1"},
			{"tcp4", "0.0.0.0", "127.0.0.1"},
			{"tcp", "::", "127.0.0.1 ::1"},
		} {
			t.Run(fmt.Sprintf("managed=%v %s", managed, test.host), func(t *testing.T) {
				server, port := openPort(t)
				output := servePort(t, managed, server, test.network, net.JoinHostPort(test.host, strconv.Itoa(port)))
				for _, address := range strings.Fields(test.reachable) {
					if got := readPort(address, port); got != "connected served" {
						t.Errorf("%s: %s, output=%s", address, got, output)
					}
				}
				requireHidden(t, addresses, port)
			})
		}
		t.Run(fmt.Sprintf("managed=%v refused", managed), func(t *testing.T) {
			server, port := openPort(t)
			_, undeclared := openPort(t)
			for _, address := range []string{"127.0.0.1:" + strconv.Itoa(undeclared), "0.0.0.0:0", net.JoinHostPort(strings.Split(addresses[0], "%")[0], strconv.Itoa(port))} {
				if output := servePort(t, managed, server, "tcp", address); !strings.Contains(output.String(), "listen-failed") {
					t.Errorf("%s was not refused: %s", address, output)
				}
			}
		})
	}
}

func TestDarwinServedPortFollowsNetworkChanges(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	addresses := networkAddresses(t)
	var connected atomic.Bool
	defer portrelay.SetLANAddressesForTest(func(all []netip.Addr) []netip.Addr {
		if connected.Load() {
			return all
		}
		return nil
	})()
	server, port := openPort(t)
	servePort(t, false, server, "tcp", net.JoinHostPort("::", strconv.Itoa(port)))
	if !slices.ContainsFunc(addresses, func(address string) bool { return readPort(address, port) == "connected served" }) {
		t.Fatalf("before the change the port is not reachable at any of %v", addresses)
	}
	connected.Store(true)
	time.Sleep(2 * time.Second)
	requireHidden(t, addresses, port)
	if got := readPort("127.0.0.1", port); got != "connected served" {
		t.Errorf("localhost: %s", got)
	}
	server.Close()
	time.Sleep(2 * time.Second)
	requireHidden(t, addresses, port)
}

func TestDarwinServedPortIsClosedToOtherChats(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	server, port := openPort(t)
	servePort(t, false, server, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	root := t.TempDir()
	run := func(managed bool, access portrelay.Access, command string) string {
		ctx := portContext(t, root, managed, access)
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
		cmd.Dir = root
		closeSandbox, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			t.Fatal(err)
		}
		defer closeSandbox()
		output, _ := isolation.CombinedOutput(cmd)
		return string(output)
	}
	direct := fmt.Sprintf("/usr/bin/nc -w 2 127.0.0.1 %d </dev/null", port)
	for _, managed := range []bool{false, true} {
		if output := run(managed, portrelay.Access{Routes: server.Routes()}, direct); !strings.Contains(output, "served") {
			t.Errorf("managed=%v same chat: %q", managed, output)
		}
		if output := run(managed, portrelay.Access{}, direct); strings.Contains(output, "served") {
			t.Errorf("managed=%v other chat: %q", managed, output)
		}
	}
	if output := run(true, portrelay.Access{}, fmt.Sprintf("curl -s -m 5 --http0.9 http://127.0.0.1:%d/", port)); strings.Contains(output, "served") {
		t.Errorf("other chat through the Web proxy: %q", output)
	}
}
