package parent

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
)

var (
	uninstrumentedWorkerOnce sync.Once
	uninstrumentedWorkerBin  string
	uninstrumentedWorkerErr  error
)

func RaceBuild() bool { return raceEnabled() }

func WorkerPath() (string, error) { return workerExecutablePath() }

func uninstrumentedWorkerPath() (string, error) {
	uninstrumentedWorkerOnce.Do(func() {
		uninstrumentedWorkerBin, uninstrumentedWorkerErr = buildUninstrumentedWorker()
	})
	return uninstrumentedWorkerBin, uninstrumentedWorkerErr
}

func buildUninstrumentedWorker() (string, error) {
	modRoot, err := compile.ModuleDir()
	if err != nil {
		return "", err
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return "", fmt.Errorf("sandbox worker build: %w", err)
	}
	name := "sandbox-worker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	outDir := filepath.Join(os.TempDir(), "solomon-sandbox-worker")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(outDir, name)
	cmd := childproc.Command(goBin, "build", "-o", out, "./cmd/sandbox-worker")
	cmd.Dir = modRoot
	cmd.Env = workerBuildEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker build failed", logging.LogOptions{Params: map[string]any{"err": err.Error(), "stderr": detail}})
		if detail == "" {
			return "", fmt.Errorf("sandbox worker build: %w", err)
		}
		return "", fmt.Errorf("sandbox worker build: %w: %s", err, detail)
	}
	return out, nil
}

func workerBuildEnv() []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "CGO_ENABLED":
			continue
		case "GOFLAGS":
			value = stripRaceFlag(value)
			if value == "" {
				continue
			}
			env = append(env, key+"="+value)
		default:
			env = append(env, entry)
		}
	}
	return append(env, "CGO_ENABLED=0")
}

func stripRaceFlag(flags string) string {
	parts := strings.Fields(flags)
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "-race" || part == "--race" {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, " ")
}
