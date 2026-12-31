package chatstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

var errPartialSession = errors.New("a partially loaded chat cannot be saved")

func ReadSessionView(project, id string) (*Session, error) {
	session, err := readStoredView(project, id, nil)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return ReadSession(project, id)
	}
	FinishSessionLoad(session)
	return session, nil
}

func ReadArchiveView(project, id string, snapshot int) (*Session, error) {
	session, err := readStoredView(project, id, &snapshot)
	if err == nil && session == nil {
		return ReadSession(project, id)
	}
	return session, err
}

func readStoredView(project, id string, snapshot *int) (*Session, error) {
	db, home, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	key, session, known, err := readStoredSession(tx, project, id)
	if err != nil {
		return nil, err
	}
	if session == nil {
		if known {
			return nil, os.ErrNotExist
		}
		return nil, nil
	}
	first, latest := "main", "main"
	if count := len(session.UncompactedRaw); count > 0 {
		latest = fmt.Sprintf("snapshot/%d", count-1)
	}
	if snapshot != nil {
		first = fmt.Sprintf("snapshot/%d", *snapshot)
		latest = first
	}
	rows, err := tx.Query(`
SELECT membership.stream, message.role, message.content, message.metadata
FROM chat_membership membership JOIN chat_message message ON message.sha256 = membership.message_id
WHERE membership.session_id = ? AND membership.stream IN (?, ?)
ORDER BY membership.stream, membership.position`, key, first, latest)
	if err != nil {
		return nil, err
	}
	stored, err := scanMessageRows(rows)
	if err != nil {
		return nil, err
	}
	if err := fillStreams(home, session, stored); err != nil {
		return nil, err
	}
	session.partial = true
	return session, nil
}

func readStoredSession(tx *sql.Tx, project, id string) (key string, session *Session, known bool, err error) {
	var metadata, currentID, fileAccess, webAccess, usageAccess, modelProvider, modelID string
	var version int
	err = tx.QueryRow(`
SELECT c.sha256, c.metadata, c.chat_id, c.format_version, c.file_access, c.web_access, c.usage_access, c.model_provider, c.model_id
FROM chat_session c JOIN chat_legacy_alias a ON a.session_id = c.sha256
WHERE a.project_id = ? AND a.chat_id = ?`, project, id).Scan(&key, &metadata, &currentID, &version, &fileAccess, &webAccess, &usageAccess, &modelProvider, &modelID)
	if errors.Is(err, sql.ErrNoRows) {
		err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM chat_legacy_alias WHERE project_id = ? AND chat_id = ?)", project, id).Scan(&known)
		return "", nil, known, err
	}
	if err != nil {
		return "", nil, false, err
	}
	if version != chatFormatVersion {
		return "", nil, true, fmt.Errorf("unsupported chat format version %d", version)
	}
	session = &Session{}
	if err := json.Unmarshal([]byte(metadata), session); err != nil {
		return "", nil, true, err
	}
	session.ID = currentID
	session.FileAccess, session.WebAccess, session.UsageAccess = fileAccess, webAccess, usageAccess
	session.ModelProvider, session.ModelID = modelProvider, modelID
	return key, session, true, nil
}
