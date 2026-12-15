package support

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

const serverLogTailBytes = 8 * 1024
const serverLogTailLines = 40

func Diagnostics(ctx context.Context) string {
	var out strings.Builder
	line := func(format string, args ...any) {
		out.WriteString("[support] " + logging.RedactReport(fmt.Sprintf(format, args...)) + "\n")
	}
	line("report collected by solomon support version=%s os=%s/%s at=%s", Version(), runtime.GOOS, runtime.GOARCH, logging.ReportStamp())
	state, err := serverruntime.LoadState()
	switch {
	case errors.Is(err, os.ErrNotExist):
		line("daemon state: missing")
	case err != nil:
		line("daemon state: unreadable (%v)", err)
	default:
		alive := state.PID > 1 && state.PIDIdentity != "" && processidentity.Read(state.PID) == state.PIDIdentity
		line("daemon state: pid=%d process_alive=%t port=%s version=%s mode=%s vite=%s started=%s", state.PID, alive, urlPort(state.URL), state.Version, state.Mode, state.Vite, state.StartedAt.UTC().Format(time.RFC3339))
		line("daemon health at state port: %s", probe(ctx, state))
	}
	if port, err := config.ConfiguredServerPort(); err != nil {
		line("configured port: unreadable (%v)", err)
	} else {
		line("configured port: %d health: %s", port, probe(ctx, serverruntime.State{URL: "http://127.0.0.1:" + strconv.Itoa(port)}))
	}
	if running, err := serverruntime.LoadRunningState(ctx); err != nil {
		line("verified daemon: none (%v)", err)
	} else {
		line("verified daemon: pid=%d port=%s", running.PID, urlPort(running.URL))
	}
	line("server.log tail:")
	for _, entry := range serverLogTail() {
		line("  %s", entry)
	}
	return strings.TrimRight(out.String(), "\n")
}

func probe(ctx context.Context, state serverruntime.State) string {
	started := time.Now()
	health, err := serverruntime.ReadHealth(ctx, state)
	elapsed := time.Since(started).Round(time.Millisecond)
	if err != nil {
		return fmt.Sprintf("failed after %s (%v)", elapsed, err)
	}
	return fmt.Sprintf("ok=%t pid=%d version=%s api=%s gui=%s active_runs=%d in %s", health.OK, health.Server.PID, health.Server.Version, health.API, health.GUI, health.ActiveRuns, elapsed)
}

func urlPort(raw string) string {
	index := strings.LastIndex(raw, ":")
	if index < 0 {
		return "unknown"
	}
	return raw[index+1:]
}

func serverLogTail() []string {
	path, err := serverruntime.LogPath()
	if err != nil {
		return []string{"unavailable: " + err.Error()}
	}
	file, err := os.Open(path)
	if err != nil {
		return []string{"unavailable: " + err.Error()}
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > serverLogTailBytes {
		_, _ = file.Seek(-serverLogTailBytes, io.SeekEnd)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return []string{"unavailable: " + err.Error()}
	}
	lines := strings.Split(strings.TrimSpace(strings.ToValidUTF8(string(data), "")), "\n")
	if len(lines) > serverLogTailLines {
		lines = lines[len(lines)-serverLogTailLines:]
	}
	for i, entry := range lines {
		lines[i] = strings.TrimRight(entry, "\r")
	}
	return lines
}
