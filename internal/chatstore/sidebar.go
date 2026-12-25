package chatstore

import (
	"context"
	"database/sql"
	"sort"
	"time"
)

type SidebarOptions struct {
	Pinned         []string
	CompletedLimit int
	Completed      func(*Session) bool
}

type SidebarSummaries struct {
	Active         []*Session
	Completed      []*Session
	CompletedCount int
}

func sidebarActivity(session *Session) time.Time {
	sent := summaryLastUserActivity(session)
	if sent.IsZero() {
		return session.CreatedAt
	}
	return sent
}

func ListSidebarSummaries(project string, options SidebarOptions) (SidebarSummaries, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return SidebarSummaries{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return SidebarSummaries{}, err
	}
	defer tx.Rollback()

	sessions, err := storedSidebar(tx, project)
	if err != nil {
		return SidebarSummaries{}, err
	}
	legacy, err := legacySummaries(project, func() (map[string]bool, error) {
		return legacyChatAliases(tx, project)
	})
	if err != nil {
		return SidebarSummaries{}, err
	}
	sessions = append(sessions, legacy...)
	rank := make(map[string]int, len(options.Pinned))
	for index, id := range options.Pinned {
		rank[id] = index + 1
	}
	sort.Slice(sessions, func(i, j int) bool {
		if left, right := rank[sessions[i].ID], rank[sessions[j].ID]; left != right {
			return left != 0 && (right == 0 || left < right)
		}
		left, right := sidebarActivity(sessions[i]), sidebarActivity(sessions[j])
		if left.Equal(right) {
			return sessions[i].ID < sessions[j].ID
		}
		return left.After(right)
	})
	var result SidebarSummaries
	for _, session := range sessions {
		if rank[session.ID] != 0 || options.Completed == nil || !options.Completed(session) {
			result.Active = append(result.Active, session)
			continue
		}
		result.CompletedCount++
		if len(result.Completed) < options.CompletedLimit {
			result.Completed = append(result.Completed, session)
		}
	}
	return result, nil
}

func storedSidebar(tx *sql.Tx, project string) ([]*Session, error) {
	rows, err := tx.Query("SELECT chat_id, title, epoch_ns, last_activity, last_user_activity FROM chat_session WHERE project_id = ?", project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Session
	for rows.Next() {
		var v Session
		var epoch int64
		var last, lastUser string
		if err := rows.Scan(&v.ID, &v.Title, &epoch, &last, &lastUser); err != nil {
			return nil, err
		}
		if epoch != (time.Time{}).UnixNano() {
			v.CreatedAt = time.Unix(0, epoch).UTC()
		}
		if v.LastMessageAt, err = time.Parse(time.RFC3339Nano, last); err != nil {
			return nil, err
		}
		if v.LastUserMessageAt, err = time.Parse(time.RFC3339Nano, lastUser); err != nil {
			return nil, err
		}
		result = append(result, &v)
	}
	return result, rows.Err()
}
