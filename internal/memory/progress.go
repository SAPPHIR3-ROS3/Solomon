package memory

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type ChatKey struct {
	Project string `json:"project"`
	Chat    string `json:"chat"`
}

type Progress struct {
	ReadUntil time.Time
	TriedAt   time.Time
	Failures  int
	Detail    string
	Saved     int
}

func ReadProgress(ctx context.Context) (map[ChatKey]Progress, error) {
	found := map[ChatKey]Progress{}
	err := whenStored(ctx, read, func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT project_id, chat_id, read_ns, tried_ns, failures, detail, saved FROM capture")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key ChatKey
			var progress Progress
			var until, tried int64
			if err := rows.Scan(&key.Project, &key.Chat, &until, &tried, &progress.Failures, &progress.Detail, &progress.Saved); err != nil {
				return err
			}
			progress.ReadUntil, progress.TriedAt = fromNano(until), fromNano(tried)
			found[key] = progress
		}
		return rows.Err()
	})
	return found, err
}

func SaveProgress(ctx context.Context, key ChatKey, progress Progress) error {
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO capture(project_id, chat_id, read_ns, tried_ns, failures, detail, saved) VALUES (?, ?, ?, ?, ?, ?, ?)",
			key.Project, key.Chat, toNano(progress.ReadUntil), toNano(progress.TriedAt), progress.Failures, progress.Detail, progress.Saved)
		return err
	})
}

func SaveStatus(ctx context.Context, snapshot string) error {
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO capture_status(id, snapshot) VALUES (1, ?)", snapshot)
		return err
	})
}

func LoadStatus(ctx context.Context) (snapshot string, err error) {
	err = whenStored(ctx, read, func(tx *sql.Tx) error {
		err := tx.QueryRow("SELECT snapshot FROM capture_status WHERE id = 1").Scan(&snapshot)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return snapshot, err
}

func Urgent(ctx context.Context) (chats int, err error) {
	err = whenStored(ctx, read, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT coalesce(max(chats), 0) FROM capture_urgent").Scan(&chats)
	})
	return chats, err
}

func SetUrgent(ctx context.Context, chats int) error {
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO capture_urgent(id, chats) VALUES (1, ?)", chats)
		return err
	})
}

func TakeUrgent(ctx context.Context) error {
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE capture_urgent SET chats = chats - 1 WHERE chats > 0")
		return err
	})
}

func toNano(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.UnixNano()
}

func fromNano(value int64) time.Time {
	if value == 0 {
		return time.Time{}
	}
	return time.Unix(0, value).UTC()
}
