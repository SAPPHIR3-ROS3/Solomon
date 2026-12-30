package logging

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const NotificationPageSize = 50

const notificationCountWindow = 7 * 24 * time.Hour

type NotificationPage struct {
	Entries   []Notification `json:"entries"`
	WeekCount int            `json:"weekCount"`
	Next      string         `json:"next"`
}

type datedNotification struct {
	Notification
	at time.Time
}

func (left datedNotification) newerThan(right datedNotification) bool {
	if left.at.Equal(right.at) {
		return left.ID > right.ID
	}
	return left.at.After(right.at)
}

type notificationFile struct {
	size     int64
	modified time.Time
	entries  []Notification
}

var notificationFiles map[string]notificationFile
var notificationHistory []datedNotification
var notificationHistoryMemory int

var notificationLogPattern = regexp.MustCompile(`^\[([^]]+)\]\[(ERROR|WARNING|SYSTEM)\]\[[^]]*\]\[[^]]*\] (.*)$`)
var logEntryPattern = regexp.MustCompile(`^\[[^]]+\]\[[A-Z]+\]\[[^]]*\]\[[^]]*\] `)

func resetNotificationHistory() {
	notificationFiles, notificationHistory, notificationHistoryMemory = nil, nil, 0
}

func ReadNotifications() ([]Notification, error) {
	history, err := loadNotificationHistory()
	if err != nil {
		return nil, err
	}
	return plainNotifications(history), nil
}

func ReadNotificationPage(before string) (NotificationPage, error) {
	history, err := loadNotificationHistory()
	if err != nil {
		return NotificationPage{}, err
	}
	start := 0
	if before != "" {
		date, id, _ := strings.Cut(before, ",")
		cursor := dateNotification(Notification{ID: id, CreatedAt: date})
		start = sort.Search(len(history), func(i int) bool { return cursor.newerThan(history[i]) })
	}
	end := min(start+NotificationPageSize, len(history))
	oldest := time.Now().Add(-notificationCountWindow)
	page := NotificationPage{
		Entries:   plainNotifications(history[start:end]),
		WeekCount: sort.Search(len(history), func(i int) bool { return history[i].at.Before(oldest) }),
	}
	if end > start && end < len(history) {
		page.Next = history[end-1].CreatedAt + "," + history[end-1].ID
	}
	return page, nil
}

func dateNotification(entry Notification) datedNotification {
	at, _ := time.Parse(time.RFC3339Nano, entry.CreatedAt)
	return datedNotification{Notification: entry, at: at}
}

func plainNotifications(history []datedNotification) []Notification {
	result := make([]Notification, len(history))
	for index, entry := range history {
		result[index] = entry.Notification
	}
	return result
}

func loadNotificationHistory() ([]datedNotification, error) {
	logMu.Lock()
	defer logMu.Unlock()
	files, changed, err := loadNotificationFiles()
	if err != nil {
		return nil, err
	}
	if !changed && notificationHistory != nil && notificationHistoryMemory == len(notificationMemory) {
		return notificationHistory, nil
	}
	entries := make(map[string]datedNotification)
	add := func(entry Notification) {
		if !isGoodbyeNotification(entry) {
			entry.Message = readableNotificationMessage(entry.Message)
			entries[entry.ID] = dateNotification(entry)
		}
	}
	for _, file := range files {
		for _, entry := range file.entries {
			add(entry)
		}
	}
	for _, entry := range notificationMemory {
		add(entry)
	}
	history := make([]datedNotification, 0, len(entries))
	for _, entry := range entries {
		history = append(history, entry)
	}
	sort.Slice(history, func(i, j int) bool { return history[i].newerThan(history[j]) })
	notificationFiles, notificationHistory, notificationHistoryMemory = files, history, len(notificationMemory)
	return history, nil
}

func loadNotificationFiles() (map[string]notificationFile, bool, error) {
	files := make(map[string]notificationFile)
	changed := false
	if globalLogDir != "" {
		paths, err := filepath.Glob(filepath.Join(globalLogDir, "*.log"))
		if err != nil {
			return nil, false, err
		}
		for _, path := range append(paths, filepath.Join(globalLogDir, "notifications.jsonl")) {
			info, err := os.Stat(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			if known, ok := notificationFiles[path]; ok && known.size == info.Size() && known.modified.Equal(info.ModTime()) {
				files[path] = known
				continue
			}
			entries, err := parseNotificationFile(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			files[path] = notificationFile{size: info.Size(), modified: info.ModTime(), entries: entries}
			changed = true
		}
	}
	return files, changed || len(files) != len(notificationFiles), nil
}

func parseNotificationFile(path string) ([]Notification, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var entries []Notification
	var pending *Notification
	flush := func() {
		if pending != nil {
			entries = append(entries, notification(pending.CreatedAt, pending.Level, pending.Message))
			pending = nil
		}
	}
	journal := filepath.Ext(path) == ".jsonl"
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if journal {
			var entry Notification
			if json.Unmarshal([]byte(line), &entry) == nil && entry.ID != "" {
				entries = append(entries, entry)
			}
		} else if match := notificationLogPattern.FindStringSubmatch(line); match != nil {
			flush()
			entry := notification(match[1], strings.ToLower(match[2]), match[3])
			pending = &entry
		} else if logEntryPattern.MatchString(line) {
			flush()
		} else if pending != nil {
			pending.Message += "\n" + line
		}
	}
	flush()
	return entries, scanner.Err()
}
