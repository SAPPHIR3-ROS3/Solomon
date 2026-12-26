package chatstore

import "os"

func UpdateModel(project, chatID, provider, model string) error {
	db, _, err := openChatDatabase()
	if err != nil {
		return err
	}
	defer db.Close()
	result, err := db.Exec(`
UPDATE chat_session SET model_provider = ?, model_id = ?
WHERE sha256 = (SELECT session_id FROM chat_legacy_alias WHERE project_id = ? AND chat_id = ?)`,
		provider, model, project, chatID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows == 0 {
		return os.ErrNotExist
	}
	return err
}
