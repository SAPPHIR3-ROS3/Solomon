package tooloutput

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

func RemoveDeletedChat(projectHex string, chatIDs []string) error {
	if err := errors.Join(removeSpills(projectHex, chatIDs), memory.ForgetChats(context.Background(), projectHex, chatIDs)); err != nil {
		return err
	}
	return chatstore.FinishChatDeletion(projectHex, chatIDs)
}

func RetryPendingDeletions() {
	pending, err := chatstore.PendingChatDeletions()
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "list pending chat deletions failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return
	}
	for _, deletion := range pending {
		if err := RemoveDeletedChat(deletion.ProjectID, []string{deletion.ChatID}); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "retry chat data removal failed", logging.LogOptions{Params: map[string]any{"project": deletion.ProjectID, "chat": deletion.ChatID, "err": err.Error()}})
		}
	}
}

func removeSpills(projectHex string, chatIDs []string) error {
	dir, err := chatstore.TempDir(projectHex)
	if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, file := range files {
		if file.IsDir() || !spillBelongsTo(file.Name(), chatIDs) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, file.Name())); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
