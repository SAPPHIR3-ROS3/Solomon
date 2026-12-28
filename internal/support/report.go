package support

import (
	"context"
	"encoding/json"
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
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/delivery"
)

var ErrNoteTooLong = fmt.Errorf("note is longer than %d characters", logging.ReportNoteLimit)

func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || strings.TrimSpace(info.Main.Version) == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}

const clientErrorLimit = 30
const clientErrorLength = 500

const collectTime = 25 * time.Second

func Submit(ctx context.Context, note string, clientErrors []string) (delivery.Outcome, error) {
	payload, err := Build(ctx, note, clientErrors)
	if err != nil {
		return delivery.Outcome{}, err
	}
	return delivery.Deliver(ctx, payload)
}

func Build(ctx context.Context, note string, clientErrors []string) ([]byte, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > logging.ReportNoteLimit {
		return nil, ErrNoteTooLong
	}
	ctx, cancel := context.WithTimeout(ctx, collectTime)
	defer cancel()
	home, homeErr := paths.SolomonHome()
	sections := []string{}
	add := func(name string, collect func() string) {
		defer func() {
			if failure := recover(); failure != nil {
				sections = append(sections, "[support] "+name+" unavailable: "+logging.RedactReport(fmt.Sprint(failure)))
			}
		}()
		if text := collect(); text != "" {
			sections = append(sections, text)
		}
	}
	add("logs", func() string {
		if homeErr != nil {
			return "[support] Solomon home unavailable: " + logging.RedactReport(homeErr.Error())
		}
		return logging.ReportLogsForHome(ctx, home)
	})
	add("GUI errors", func() string { return clientErrorSection(clientErrors) })
	add("diagnostics", func() string { return Diagnostics(ctx) })
	memory := memoryprofile.Report{}
	add("memory", func() string {
		memory = daemonMemory(ctx, home)
		return ""
	})
	return BuildPayload(note, strings.Join(sections, "\n"), memory)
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
	response, err := networkhttp.DefaultClient.Do(request)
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
