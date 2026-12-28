package logging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
)

const ReportByteLimit = 48 * 1024
const ReportLogByteLimit = 32 * 1024
const ReportNoteLimit = 500

var reportEmail = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
var reportIPv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
var reportBearer = regexp.MustCompile(`(?i)\bBearer\s+\S+`)
var reportPrefixedSecret = regexp.MustCompile(`\b(?:sk|pk|api|key|token)[-_][A-Za-z0-9_\-]{8,}\b`)
var reportLongSecret = regexp.MustCompile(`\b[A-Za-z0-9+/_-]{40,}={0,2}\b`)
var reportQuery = regexp.MustCompile(`\?[^\s"'?#]*=[^\s"']*`)
var reportPath = regexp.MustCompile(`(?:[A-Za-z]:\\|/|~/)(?:[\w.+@~-]+[/\\])+[\w.+@~-]*`)

func RedactReport(text string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		text = strings.ReplaceAll(text, home, "<path>")
	}
	if current, err := user.Current(); err == nil {
		text = replaceIdent(text, current.Username)
		text = replaceIdent(text, current.Name)
	}
	text = replaceIdent(text, os.Getenv("USER"))
	text = replaceIdent(text, os.Getenv("USERNAME"))
	text = reportEmail.ReplaceAllString(text, "<email>")
	text = reportBearer.ReplaceAllString(text, "Bearer <secret>")
	text = reportPrefixedSecret.ReplaceAllString(text, "<secret>")
	text = reportQuery.ReplaceAllString(text, "?<query>")
	text = reportPath.ReplaceAllString(text, "<path>")
	text = reportLongSecret.ReplaceAllString(text, "<secret>")
	text = reportIPv4.ReplaceAllString(text, "<ip>")
	return text
}

func replaceIdent(text, ident string) string {
	ident = strings.TrimSpace(ident)
	if len(ident) < 3 {
		return text
	}
	return regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(ident)+`\b`).ReplaceAllString(text, "<user>")
}

func ReportLogs() (string, error) {
	logMu.Lock()
	dir := globalLogDir
	logMu.Unlock()
	return ReportLogsFrom(dir)
}

const reportImportantLimit = ReportLogByteLimit * 5 / 8
const reportDatabaseRows = 500

type reportEntry struct {
	order     int64
	text      string
	important bool
}

func ReportLogsForHome(ctx context.Context, home string) string {
	note := ""
	path, err := database.Path(home, database.Logs)
	if err == nil {
		_, err = os.Stat(path)
	}
	if err == nil {
		entries, err := reportDatabaseEntries(ctx, path)
		if err == nil && len(entries) > 0 {
			return selectReportEntries(entries)
		}
		if err != nil {
			note = "[support] log database unreadable: " + RedactReport(err.Error())
		}
	}
	logs, err := ReportLogsFrom(filepath.Join(home, "logs"))
	if err != nil {
		note = strings.TrimPrefix(note+"\n[support] log files unreadable: "+RedactReport(err.Error()), "\n")
	}
	if note == "" || logs == "" {
		return logs + note
	}
	return logs + "\n" + note
}

func reportDatabaseEntries(ctx context.Context, path string) ([]reportEntry, error) {
	db, err := database.OpenReadOnly(ctx, path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var entries []reportEntry
	for _, important := range []bool{true, false} {
		levels := []any{"INFO"}
		query := `SELECT epoch_ns, message FROM log_event WHERE source = 'application' AND level = ? ORDER BY day DESC, epoch_ns DESC LIMIT ?`
		if important {
			levels = []any{"ERROR", "WARNING"}
			query = `SELECT epoch_ns, message FROM log_event WHERE source = 'application' AND level IN (?, ?) ORDER BY day DESC, epoch_ns DESC LIMIT ?`
		}
		rows, err := db.QueryContext(ctx, query, append(levels, reportDatabaseRows)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var entry reportEntry
			if err := rows.Scan(&entry.order, &entry.text); err != nil {
				rows.Close()
				return nil, err
			}
			entry.important = important
			entries = append(entries, entry)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return entries, nil
}

func ReportLogsFrom(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".log" {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	var selected []reportEntry
	var failures []error
	raw := 0
	order := int64(0)
	for _, path := range files {
		lines, err := reportLines(path)
		if err != nil {
			failures = append(failures, err)
		}
		for i := len(lines) - 1; i >= 0 && raw < ReportLogByteLimit*8; i-- {
			line := lines[i]
			if !reportWanted(line) {
				continue
			}
			order--
			selected = append(selected, reportEntry{order: order, text: line, important: !strings.Contains(line, "][INFO][")})
			raw += len(line) + 1
		}
		if raw >= ReportLogByteLimit*8 {
			break
		}
	}
	return selectReportEntries(selected), errors.Join(failures...)
}

func selectReportEntries(entries []reportEntry) string {
	for i := range entries {
		entries[i].text = RedactReport(entries[i].text)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].order > entries[j].order })
	entries = collapseRepeatedEntries(entries)
	chosen := make([]bool, len(entries))
	used := 0
	take := func(limit int, important bool) {
		for i, entry := range entries {
			if chosen[i] || (important && !entry.important) {
				continue
			}
			size := len(entry.text) + 1
			if used+size > limit {
				continue
			}
			chosen[i] = true
			used += size
		}
	}
	take(reportImportantLimit, true)
	take(ReportLogByteLimit+1, false)
	var picked []reportEntry
	for i, entry := range entries {
		if chosen[i] {
			picked = append(picked, entry)
		}
	}
	if len(picked) == 0 && len(entries) > 0 {
		text := entries[0].text
		return text[len(text)-ReportLogByteLimit:]
	}
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].order < picked[j].order })
	lines := make([]string, len(picked))
	for i, entry := range picked {
		lines[i] = entry.text
	}
	return strings.Join(lines, "\n")
}

var reportStamp = regexp.MustCompile(`^\[([^\]]+)\]`)
var reportNumber = regexp.MustCompile(`\b[0-9a-fA-F]*\d[0-9a-fA-F-]*\b|\d+`)

func collapseRepeatedEntries(newestFirst []reportEntry) []reportEntry {
	type group struct {
		index  int
		count  int
		oldest string
	}
	groups := map[string]*group{}
	var kept []reportEntry
	for _, entry := range newestFirst {
		key := reportNumber.ReplaceAllString(reportStamp.ReplaceAllString(entry.text, ""), "#")
		stamp := ""
		if match := reportStamp.FindStringSubmatch(entry.text); match != nil {
			stamp = match[1]
		}
		if existing, ok := groups[key]; ok {
			existing.count++
			existing.oldest = stamp
			continue
		}
		groups[key] = &group{index: len(kept), count: 1, oldest: stamp}
		kept = append(kept, entry)
	}
	for _, current := range groups {
		if current.count > 1 {
			kept[current.index].text += fmt.Sprintf(" [repeated %d times since %s]", current.count, current.oldest)
		}
	}
	return kept
}

func reportWanted(line string) bool {
	return strings.Contains(line, "][ERROR][") || strings.Contains(line, "][WARNING][") || strings.Contains(line, "][INFO][")
}

const reportFileTail = 8 * 1024 * 1024
const reportLineLimit = 16 * 1024

func reportLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > reportFileTail {
		if _, err := file.Seek(-reportFileTail, io.SeekEnd); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(file, reportFileTail))
	var lines []string
	for line := range bytes.Lines(data) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) > reportLineLimit {
			line = line[:reportLineLimit]
		}
		lines = append(lines, strings.ToValidUTF8(string(line), ""))
	}
	return lines, err
}

func ReportStamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
