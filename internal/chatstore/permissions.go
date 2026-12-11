package chatstore

import (
	"os"
)

func UpdatePermissions(project, chatID string, fileAccess, webAccess *string, usage ...*string) error {
	db, _, err := openChatDatabase()
	if err != nil {
		return err
	}
	defer db.Close()
	var usageAccess *string
	if len(usage) > 0 {
		usageAccess = usage[0]
	}
	result, err := db.Exec(`
UPDATE chat_session SET file_access = COALESCE(?, file_access), web_access = COALESCE(?, web_access), usage_access = COALESCE(?, usage_access)
WHERE sha256 = (SELECT session_id FROM chat_legacy_alias WHERE project_id = ? AND chat_id = ?)`,
		fileAccess, webAccess, usageAccess, project, chatID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows == 0 {
		return os.ErrNotExist
	}
	return err
}
