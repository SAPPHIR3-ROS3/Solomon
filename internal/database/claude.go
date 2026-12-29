package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const claudeSessionLifetime = 30 * 24 * time.Hour

func ClaudeSession(ctx context.Context, db *sql.DB, conversation string) ([]byte, error) {
	var content []byte
	err := db.QueryRowContext(ctx, "SELECT content FROM claude_session WHERE conversation = ?", conversation).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return content, err
}

func SaveClaudeSession(ctx context.Context, db *sql.DB, conversation string, content []byte) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now()
	if _, err := tx.ExecContext(ctx, "DELETE FROM claude_session WHERE conversation = ? OR epoch_ns < ?", conversation, now.Add(-claudeSessionLifetime).UnixNano()); err != nil {
		return err
	}
	if len(content) > 0 {
		if _, err := tx.ExecContext(ctx, "INSERT INTO claude_session(conversation, epoch_ns, content) VALUES (?, ?, ?)", conversation, now.UnixNano(), content); err != nil {
			return err
		}
	}
	return tx.Commit()
}
