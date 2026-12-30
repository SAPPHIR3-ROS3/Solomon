package logging

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Notification struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Action    string `json:"action,omitempty"`
}

const NotificationReport = "report"

var notificationMemory []Notification

func formatNotificationDetails(parameters map[string]any) string {
	keys := make([]string, 0, len(parameters))
	for key := range parameters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := make([]string, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, fmt.Sprintf("%s: %v", key, parameters[key]))
	}
	return strings.Join(fields, ", ")
}

func joinNotificationDetails(message, details string) string {
	if details == "" {
		return message
	}
	return message + " | " + details
}

func readableNotificationMessage(message string) string {
	summary, details, found := strings.Cut(message, " | map[")
	if found && strings.HasSuffix(details, "]") {
		return joinNotificationDetails(summary, strings.TrimSpace(strings.TrimSuffix(details, "]")))
	}
	return message
}

func notification(date, level, message string) Notification {
	sum := sha256.Sum256([]byte(date + "\x00" + level + "\x00" + message))
	return Notification{ID: fmt.Sprintf("%x", sum), CreatedAt: date, Level: level, Message: message}
}

// RecordNotification keeps system output and GUI errors independently of chat transcripts.
func RecordNotification(level, message string) { recordNotification(level, message, "") }

func RecordProblem(message string) { recordNotification("error", message, NotificationReport) }

func recordNotification(level, message, action string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	entry := notification(time.Now().UTC().Format(time.RFC3339Nano), level, message)
	entry.Action = action
	recordNotificationLocked(entry)
}

func isGoodbyeNotification(entry Notification) bool {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(entry.Message), "\n")
	return strings.EqualFold(entry.Level, "system") && strings.TrimSpace(firstLine) == "Goodbye."
}

func recordNotificationLocked(entry Notification) {
	if isGoodbyeNotification(entry) {
		return
	}
	notificationMemory = append(notificationMemory, entry)
	if globalLogDir == "" {
		return
	}
	if err := os.MkdirAll(globalLogDir, 0o700); err != nil {
		storageFailure("notification_directory", err)
		return
	}
	file, err := os.OpenFile(filepath.Join(globalLogDir, "notifications.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		storageFailure("notification_open", err)
		return
	}
	defer file.Close()
	storageFailure("notification_write", json.NewEncoder(file).Encode(entry))
}

func IsolateNotificationsForTest(dir string) func() {
	logMu.Lock()
	oldDir, oldMemory := globalLogDir, notificationMemory
	globalLogDir, notificationMemory = dir, nil
	resetNotificationHistory()
	logMu.Unlock()
	return func() {
		logMu.Lock()
		defer logMu.Unlock()
		globalLogDir, notificationMemory = oldDir, oldMemory
		resetNotificationHistory()
	}
}

func ClearNotificationMemoryForTest() {
	logMu.Lock()
	notificationMemory = nil
	resetNotificationHistory()
	logMu.Unlock()
}

func RecordNotificationAtForTest(date, level, message string) {
	logMu.Lock()
	defer logMu.Unlock()
	recordNotificationLocked(notification(date, level, message))
}
