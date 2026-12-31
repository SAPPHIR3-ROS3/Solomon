package chatstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type Digest struct {
	Project   string
	Session   *Session
	Questions int
}

const digestQuery = "SELECT c.project_id, c.chat_id, c.title, c.epoch_ns, c.last_activity, c.last_user_activity, " +
	"(SELECT count(*) FROM chat_message m WHERE m.session_id = c.sha256 AND m.role = 'user' AND m.content NOT GLOB 'tool_result(*'), " +
	"CASE WHEN c.model_provider <> '' THEN json_array(c.model_provider, c.model_id) ELSE " +
	"(SELECT json_array(json_extract(m.metadata, '$.message.provider'), json_extract(m.metadata, '$.message.model')) FROM chat_message m " +
	"WHERE m.session_id = c.sha256 AND m.role = 'assistant' AND json_extract(m.metadata, '$.message.provider') <> '' " +
	"ORDER BY m.epoch_ns DESC LIMIT 1) END FROM chat_session c"

func ListDigests(ctx context.Context) ([]Digest, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, digestQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Digest
	for rows.Next() {
		digest := Digest{Session: &Session{}}
		session := digest.Session
		var epoch int64
		var last, lastUser string
		var model sql.NullString
		if err := rows.Scan(&digest.Project, &session.ID, &session.Title, &epoch, &last, &lastUser, &digest.Questions, &model); err != nil {
			return nil, err
		}
		if epoch != (time.Time{}).UnixNano() {
			session.CreatedAt = time.Unix(0, epoch).UTC()
		}
		if session.LastMessageAt, err = time.Parse(time.RFC3339Nano, last); err != nil {
			return nil, err
		}
		if session.LastUserMessageAt, err = time.Parse(time.RFC3339Nano, lastUser); err != nil {
			return nil, err
		}
		if model.Valid {
			var choice [2]string
			if err := json.Unmarshal([]byte(model.String), &choice); err != nil {
				return nil, err
			}
			session.ModelProvider, session.ModelID = choice[0], choice[1]
		}
		result = append(result, digest)
	}
	return result, rows.Err()
}

func Title(ctx context.Context, project, chat string) (title string, err error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return "", err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, "SELECT title FROM chat_session WHERE project_id = ? AND chat_id = ?", project, chat).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return title, err
}
