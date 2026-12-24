package chatstore

import (
	"context"
	"slices"
)

type ChatDeletion struct {
	ProjectID string
	ChatID    string
}

func DeleteChat(project, id string) ([]string, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids, err := chatAliases(tx, project, id)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(ids, id) {
		ids = append(ids, id)
	}
	for _, chatID := range ids {
		if _, err := tx.Exec("INSERT OR IGNORE INTO chat_deletion(project_id, chat_id) VALUES (?, ?)", project, chatID); err != nil {
			return nil, err
		}
	}
	if err := deleteStoredChat(tx, project, id); err != nil {
		return nil, err
	}
	return ids, tx.Commit()
}

func PendingChatDeletions() ([]ChatDeletion, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`
SELECT d.project_id, d.chat_id FROM chat_deletion d
WHERE NOT EXISTS (
    SELECT 1 FROM chat_legacy_alias a
    WHERE a.project_id = d.project_id AND a.chat_id = d.chat_id AND a.session_id IS NOT NULL
)
ORDER BY d.project_id, d.chat_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pending []ChatDeletion
	for rows.Next() {
		var deletion ChatDeletion
		if err := rows.Scan(&deletion.ProjectID, &deletion.ChatID); err != nil {
			return nil, err
		}
		pending = append(pending, deletion)
	}
	return pending, rows.Err()
}

func FinishChatDeletion(project string, chatIDs []string) error {
	db, _, err := openChatDatabase()
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, chatID := range chatIDs {
		if _, err := tx.Exec("DELETE FROM chat_deletion WHERE project_id = ? AND chat_id = ?", project, chatID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
