package chatstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"time"
)

func sidebarActivity(session *Session) time.Time {
	sent := summaryLastUserActivity(session)
	if sent.IsZero() {
		return session.CreatedAt
	}
	return sent
}

func ListSidebarSummaries(project string, limit int, pinned ...string) ([]*Session, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := storedSidebar(tx, project, limit, pinned)
	if err != nil {
		return nil, err
	}
	legacy, err := legacySummaries(project, func() (map[string]bool, error) {
		return legacyChatAliases(tx, project)
	})
	if err != nil {
		return nil, err
	}
	result = append(result, legacy...)
	rank := make(map[string]int, len(pinned))
	for index, id := range pinned {
		rank[id] = index + 1
	}
	sort.Slice(result, func(i, j int) bool {
		if left, right := rank[result[i].ID], rank[result[j].ID]; left != right {
			return left != 0 && (right == 0 || left < right)
		}
		left, right := sidebarActivity(result[i]), sidebarActivity(result[j])
		if left.Equal(right) {
			return result[i].ID < result[j].ID
		}
		return left.After(right)
	})
	if limit >= 0 {
		for _, session := range result {
			if rank[session.ID] == 0 {
				break
			}
			limit++
		}
		result = result[:min(limit, len(result))]
	}
	return result, nil
}

func storedSidebar(tx *sql.Tx, project string, limit int, pinned []string) ([]*Session, error) {
	query := `
SELECT chat_id, title, epoch_ns, last_user_activity FROM chat_session
WHERE project_id = ? ORDER BY sidebar_activity_ns DESC, chat_id LIMIT ?`
	args := []any{project, limit}
	if len(pinned) > 0 {
		ids, err := json.Marshal(pinned)
		if err != nil {
			return nil, err
		}
		query = `WITH pins AS (SELECT value FROM json_each(?)),
recent AS (SELECT chat_id, title, epoch_ns, last_user_activity FROM chat_session
WHERE project_id = ? AND chat_id NOT IN (SELECT value FROM pins)
ORDER BY sidebar_activity_ns DESC, chat_id LIMIT ?)
SELECT * FROM recent
UNION ALL
SELECT chat_id, title, epoch_ns, last_user_activity FROM chat_session
WHERE project_id = ? AND chat_id IN (SELECT value FROM pins)`
		args = []any{string(ids), project, limit, project}
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Session
	for rows.Next() {
		var v Session
		var epoch int64
		var last string
		if err := rows.Scan(&v.ID, &v.Title, &epoch, &last); err != nil {
			return nil, err
		}
		if epoch != (time.Time{}).UnixNano() {
			v.CreatedAt = time.Unix(0, epoch).UTC()
		}
		v.LastUserMessageAt, err = time.Parse(time.RFC3339Nano, last)
		if err != nil {
			return nil, err
		}
		result = append(result, &v)
	}
	return result, rows.Err()
}
