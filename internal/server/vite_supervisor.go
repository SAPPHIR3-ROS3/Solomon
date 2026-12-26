package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

const viteSupervisorArg = "--solomon-vite-supervisor"

type viteLifetime struct {
	pid   int
	input io.Closer
	done  chan struct{}
}

var viteLifetimes sync.Map // *exec.Cmd -> *viteLifetime

// viteCommand invokes Vite through Node directly when the local dependency is
// installed. This avoids npm.cmd/cmd.exe wrapper processes on Windows, which
// can otherwise leave transient console hosts visible in Alt+Tab. The npm
// fallback keeps the test harness and older installations working while their
// dependencies are being prepared.
func viteCommand(directory string, port int) *exec.Cmd {
	var cmd *exec.Cmd
	viteEntry := filepath.Join(directory, "node_modules", "vite", "bin", "vite.js")
	if _, err := os.Stat(viteEntry); err == nil {
		if node, lookErr := exec.LookPath("node"); lookErr == nil {
			cmd = childproc.Command(node, viteEntry, "--host", "127.0.0.1", "--port", strconv.Itoa(port))
		}
	}
	if cmd == nil {
		cmd = childproc.Command("npm", "run", "dev", "--", "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	}
	// Rolldown otherwise creates a native worker per logical CPU. Limit the
	// development server's retained allocator memory without limiting Go or builds.
	cmd.Env = append(os.Environ(), "SOLOMON_VITE_MANAGED=1", "SOLOMON_VITE_ALLOWED_HOSTS="+viteAllowedHosts())
	if os.Getenv("SOLOMON_GUI_STRICT_MODE") == "" {
		cmd.Env = append(cmd.Env, "SOLOMON_GUI_STRICT_MODE=off")
	}
	if os.Getenv("RAYON_NUM_THREADS") == "" {
		cmd.Env = append(cmd.Env, "RAYON_NUM_THREADS=2")
	}
	return cmd
}

// The private helper also works when the runtime is embedded in a test binary.
func init() {
	if len(os.Args) < 3 || os.Args[1] != viteSupervisorArg {
		return
	}
	if err := superviseVite(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func superviseVite(args []string) error {
	release, err := containViteTree()
	if err != nil {
		return err
	}
	defer release()
	command := childproc.Command(args[0], args[1:]...)
	command.Stdout, command.Stderr = os.Stderr, os.Stderr
	configureManagedProcess(command)
	if err := command.Start(); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(os.Stdout, command.Process.Pid); err != nil {
		killManagedTree(command.Process.Pid)
		_ = command.Wait()
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	ownerClosed := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(ownerClosed) }()
	select {
	case err := <-exited:
		// The leader may have crashed while its children are still running.
		killManagedTree(command.Process.Pid)
		return err
	case <-ownerClosed:
		killManagedTree(command.Process.Pid)
		<-exited
		return nil
	}
}

func startSupervisedVite(command *exec.Cmd) (*exec.Cmd, error) {
	executable, err := childproc.Executable()
	if err != nil {
		return nil, err
	}
	helper := childproc.Command(executable, append([]string{viteSupervisorArg}, command.Args...)...)
	helper.Dir, helper.Env = command.Dir, command.Env
	helper.Stderr = command.Stderr
	output, err := helper.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer output.Close()
	input, err := helper.StdinPipe()
	if err != nil {
		return nil, err
	}
	configureManagedProcess(helper)
	if err := helper.Start(); err != nil {
		_ = input.Close()
		return nil, err
	}
	lifetime := &viteLifetime{input: input, done: make(chan struct{})}
	viteLifetimes.Store(helper, lifetime)
	go func() { _ = helper.Wait(); close(lifetime.done) }()
	ready := make(chan int, 1)
	go func() {
		line, _ := bufio.NewReader(output).ReadString('\n')
		pid, _ := strconv.Atoi(strings.TrimSpace(line))
		ready <- pid
	}()
	select {
	case lifetime.pid = <-ready:
	case <-time.After(5 * time.Second):
	}
	_ = output.Close()
	if lifetime.pid <= 1 {
		stopSupervisedVite(helper)
		return nil, fmt.Errorf("Vite supervisor did not start a child")
	}
	return helper, nil
}

func stopSupervisedVite(command *exec.Cmd) bool {
	value, ok := viteLifetimes.LoadAndDelete(command)
	if !ok {
		return false
	}
	lifetime := value.(*viteLifetime)
	_ = lifetime.input.Close()
	<-lifetime.done
	return true
}

func supervisedViteExited(command *exec.Cmd) bool {
	if value, ok := viteLifetimes.Load(command); ok {
		select {
		case <-value.(*viteLifetime).done:
			return true
		default:
		}
	}
	return false
}

func managedVitePID(command *exec.Cmd) int {
	if value, ok := viteLifetimes.Load(command); ok {
		return value.(*viteLifetime).pid
	}
	return command.Process.Pid
}

func launchVite(directory string) (*url.URL, *exec.Cmd, error) {
	portListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	port := portListener.Addr().(*net.TCPAddr).Port
	_ = portListener.Close()
	viteURL, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(port))
	cmd := viteCommand(directory, port)
	cmd.Dir = directory
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	cmd, err = startSupervisedVite(cmd)
	return viteURL, cmd, err
}

func awaitVite(ctx context.Context, viteURL string, cmd *exec.Cmd) error {
	deadline := time.Now().Add(10 * time.Second)
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 250 * time.Millisecond}
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		request, err := http.NewRequestWithContext(networkhttp.Probe(ctx), http.MethodGet, viteURL, nil)
		if err != nil {
			stopManagedProcess(cmd)
			return err
		}
		response, err := client.Do(request)
		if err == nil {
			ready := response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices
			_ = response.Body.Close()
			if ready {
				return nil
			}
		}
		if supervisedViteExited(cmd) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopManagedProcess(cmd)
	return errors.New("Vite did not become ready; inspect with: solomon server logs")
}

func startVite(directory string) (*url.URL, *exec.Cmd, error) {
	viteURL, cmd, err := launchVite(directory)
	if err != nil {
		return nil, nil, err
	}
	if err := awaitVite(context.Background(), viteURL.String(), cmd); err != nil {
		return nil, nil, err
	}
	return viteURL, cmd, nil
}
