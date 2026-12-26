package database

import (
	"context"
	"database/sql"
)

func migrateChatColumns(ctx context.Context, tx *sql.Tx) error {
	for _, column := range []string{"file_access", "web_access", "usage_access", "model_provider", "model_id"} {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pragma_table_info('chat_session') WHERE name = ?)", column).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, "ALTER TABLE chat_session ADD COLUMN "+column+" TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	return nil
}
