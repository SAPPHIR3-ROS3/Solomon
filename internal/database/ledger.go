package database

import (
	"context"
	"database/sql"
	"encoding/json"
)

func migrateFileLedgers(ctx context.Context, tx *sql.Tx) error {
	keys, err := ledgerSessions(ctx, tx)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := moveFileLedger(ctx, tx, key); err != nil {
			return err
		}
	}
	return nil
}

func ledgerSessions(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT sha256 FROM chat_session WHERE instr(metadata, '"file_changes":{') > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func moveFileLedger(ctx context.Context, tx *sql.Tx, key string) error {
	var metadata string
	if err := tx.QueryRowContext(ctx, "SELECT metadata FROM chat_session WHERE sha256 = ?", key).Scan(&metadata); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(metadata), &fields) != nil {
		return nil
	}
	ledger, found := fields["file_changes"]
	if !found {
		return nil
	}
	delete(fields, "file_changes")
	remaining, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO chat_file_ledger(session_id, content) VALUES (?, ?)", key, string(ledger)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE chat_session SET metadata = ? WHERE sha256 = ?", string(remaining), key)
	return err
}
