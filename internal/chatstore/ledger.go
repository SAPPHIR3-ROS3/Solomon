package chatstore

import (
	"database/sql"
	"encoding/json"
	"errors"
)

func (s *Session) FileChangesTouched() { s.ledgerOwner = "" }

func ledgerOwner(home, project, id string) string {
	return home + "\x00" + project + "\x00" + id
}

func storeFileLedger(tx *sql.Tx, key string, ledger map[string]FileChangeLedger) error {
	if len(ledger) == 0 {
		_, err := tx.Exec("DELETE FROM chat_file_ledger WHERE session_id = ?", key)
		return err
	}
	raw, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
INSERT INTO chat_file_ledger(session_id, content) VALUES (?, ?)
ON CONFLICT(session_id) DO UPDATE SET content = excluded.content
WHERE chat_file_ledger.content IS NOT excluded.content`, key, string(raw))
	return err
}

func readFileLedger(tx *sql.Tx, key string) (map[string]FileChangeLedger, error) {
	var raw string
	err := tx.QueryRow("SELECT content FROM chat_file_ledger WHERE session_id = ?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ledger map[string]FileChangeLedger
	return ledger, json.Unmarshal([]byte(raw), &ledger)
}
