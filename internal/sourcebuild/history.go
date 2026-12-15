package sourcebuild

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

const (
	historyLimit = 500
	keptLogs     = 30
)

// HistoryPath is the JSON Lines record of finished rebuilds, oldest first.
func HistoryPath() (string, error) {
	directory, err := LogDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "history.jsonl"), nil
}

// LoadHistory returns up to limit finished rebuilds, newest first.
func LoadHistory(limit int) ([]Status, error) {
	entries, err := readHistory()
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, min(limit, len(entries)))
	for index := len(entries) - 1; index >= 0 && len(out) < limit; index-- {
		out = append(out, entries[index])
	}
	return out, nil
}

func readHistory() ([]Status, error) {
	path, err := HistoryPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Status
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		var entry Status
		if json.Unmarshal(scanner.Bytes(), &entry) == nil && entry.ID != "" {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// appendHistory records a finished rebuild, replacing an earlier entry for the
// same rebuild, keeps the history bounded and removes the oldest logs.
func appendHistory(status Status) error {
	if status.ID == "" || status.Active() {
		return nil
	}
	entries, err := readHistory()
	if err != nil {
		return err
	}
	status.LogTail, status.History, status.PID, status.Identity, status.Detail = nil, nil, 0, "", ""
	replaced := false
	for index, entry := range entries {
		if entry.ID == status.ID {
			entries[index], replaced = status, true
		}
	}
	if !replaced {
		entries = append(entries, status)
	}
	if len(entries) > historyLimit {
		entries = entries[len(entries)-historyLimit:]
	}
	var buffer bytes.Buffer
	for _, entry := range entries {
		line, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		buffer.Write(line)
		buffer.WriteByte('\n')
	}
	path, err := HistoryPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".history-*.jsonl")
	if err != nil {
		return err
	}
	_, err = temporary.Write(buffer.Bytes())
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temporary.Name())
		return err
	}
	pruneLogs(filepath.Dir(path), keptLogs)
	return nil
}

func pruneLogs(directory string, keep int) {
	logs, _ := filepath.Glob(filepath.Join(directory, "*.log"))
	if len(logs) <= keep {
		return
	}
	// IDs are timestamps, so names sort chronologically.
	sort.Strings(logs)
	for _, path := range logs[:len(logs)-keep] {
		_ = os.Remove(path)
	}
}

// Revision summarizes the source a rebuild used, e.g. "995da48a main +3".
func (s Status) Revision() string {
	var parts []string
	if s.Commit != "" {
		parts = append(parts, shortCommit(s.Commit))
	}
	if s.Branch != "" {
		parts = append(parts, s.Branch)
	}
	if s.Changes > 0 {
		parts = append(parts, fmt.Sprintf("+%d uncommitted", s.Changes))
	}
	return strings.Join(parts, " ")
}

func shortCommit(commit string) string {
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}

// WriteHistory prints rebuilds as a table, newest first.
func WriteHistory(w io.Writer, entries []Status) {
	if len(entries) == 0 {
		fmt.Fprintln(w, "No source rebuilds recorded yet.")
		return
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tRESULT\tDURATION\tSOURCE\tVERSION\tTRIGGER")
	for _, entry := range entries {
		version := entry.Version
		if entry.FromVersion != "" && entry.Version != "" && entry.FromVersion != entry.Version {
			version = entry.FromVersion + " → " + entry.Version
		}
		duration := "-"
		if !entry.StartedAt.IsZero() && !entry.FinishedAt.IsZero() {
			duration = entry.Duration().String()
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", entry.ID, entry.Phase, duration, dash(entry.Revision()), dash(version), dash(entry.Trigger))
	}
	_ = table.Flush()
	for _, entry := range entries {
		if entry.Phase == PhaseFailed && entry.Error != "" {
			fmt.Fprintf(w, "%s failed: %s\n", entry.ID, entry.Error)
		}
	}
}

func dash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// WriteStatus prints one rebuild in detail.
func WriteStatus(w io.Writer, status Status) {
	fmt.Fprintf(w, "phase:    %s\n", status.Phase)
	if status.ID != "" {
		fmt.Fprintf(w, "id:       %s\n", status.ID)
	}
	if status.Root != "" {
		fmt.Fprintf(w, "source:   %s\n", status.Root)
	}
	if revision := status.Revision(); revision != "" {
		fmt.Fprintf(w, "revision: %s\n", revision)
	}
	if status.FromVersion != "" {
		fmt.Fprintf(w, "from:     %s\n", status.FromVersion)
	}
	if status.Version != "" {
		fmt.Fprintf(w, "version:  %s\n", status.Version)
	}
	if status.Trigger != "" {
		fmt.Fprintf(w, "trigger:  %s\n", status.Trigger)
	}
	if status.Detail != "" && status.Active() {
		fmt.Fprintf(w, "detail:   %s\n", status.Detail)
	}
	if !status.StartedAt.IsZero() {
		fmt.Fprintf(w, "started:  %s\n", status.StartedAt.Local().Format(time.RFC3339))
	}
	if !status.FinishedAt.IsZero() {
		fmt.Fprintf(w, "finished: %s (%s)\n", status.FinishedAt.Local().Format(time.RFC3339), status.Duration())
	}
	if status.Error != "" {
		fmt.Fprintf(w, "error:    %s\n", status.Error)
	}
	if status.Log != "" {
		fmt.Fprintf(w, "log:      %s\n", status.Log)
	}
}
