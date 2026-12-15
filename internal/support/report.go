package support

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memoryprofile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

const endpoint = "https://solomon-reports.sapphir3ros3.workers.dev/reports"

var ErrNoteTooLong = errors.New("note is too long")

var destination = endpoint
var client = &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 20 * time.Second}

func SetDestinationForTest(target string) func() {
	previous := destination
	destination = target
	return func() { destination = previous }
}

func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || strings.TrimSpace(info.Main.Version) == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}

const clientErrorLimit = 30
const clientErrorLength = 500

func Build(ctx context.Context, note string, clientErrors []string) ([]byte, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > logging.ReportNoteLimit {
		return nil, ErrNoteTooLong
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	logs, err := logging.ReportLogsForHome(ctx, home)
	if err != nil {
		return nil, fmt.Errorf("read logs: %w", err)
	}
	sections := []string{}
	if logs != "" {
		sections = append(sections, logs)
	}
	if client := clientErrorSection(clientErrors); client != "" {
		sections = append(sections, client)
	}
	sections = append(sections, Diagnostics(ctx))
	return BuildPayload(note, strings.Join(sections, "\n"), daemonMemory(ctx, home))
}

func clientErrorSection(entries []string) string {
	if len(entries) > clientErrorLimit {
		entries = entries[:clientErrorLimit]
	}
	lines := make([]string, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		entry := strings.Join(strings.Fields(entries[i]), " ")
		if len(entry) > clientErrorLength {
			entry = entry[:clientErrorLength]
		}
		if entry != "" {
			lines = append(lines, "[gui] "+logging.RedactReport(strings.ToValidUTF8(entry, "")))
		}
	}
	return strings.Join(lines, "\n")
}

func Send(ctx context.Context, payload []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, destination, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("unable to send report: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("report was rejected: %s", response.Status)
	}
	return nil
}

func daemonMemory(ctx context.Context, home string) memoryprofile.Report {
	if state, err := serverruntime.LoadState(); err == nil {
		if report, err := fetchMemory(ctx, state.URL); err == nil {
			return report
		}
	}
	collector := memoryprofile.New(home)
	collector.Sample()
	return collector.Report()
}

func fetchMemory(ctx context.Context, base string) (memoryprofile.Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/__solomon/memory", nil)
	if err != nil {
		return memoryprofile.Report{}, err
	}
	response, err := client.Do(request)
	if err != nil {
		return memoryprofile.Report{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return memoryprofile.Report{}, fmt.Errorf("memory: %s", response.Status)
	}
	var report memoryprofile.Report
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&report)
	return report, err
}
