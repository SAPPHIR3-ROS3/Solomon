package chatstore

import "os"

// StoredTranscript returns a chat or subagent saved in the chat database
// exactly as stored, without load-time repairs or writes, for read-only
// reference. found is false when the project holds neither under id.
func StoredTranscript(project, id string) (transcript any, found bool, err error) {
	session, known, err := loadChat(project, id)
	if err != nil {
		return nil, false, err
	}
	if known && session != nil {
		return session, true, nil
	}
	for _, origin := range []string{SubOriginParent, SubOriginScheduled} {
		agent, err := readAgent(project, origin, id)
		if err == nil {
			return agent, true, nil
		}
		if !os.IsNotExist(err) {
			return nil, false, err
		}
	}
	return nil, false, nil
}

func StoredProjects(id string) ([]string, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`
SELECT project_id FROM chat_legacy_alias WHERE chat_id = ? AND session_id IS NOT NULL
UNION SELECT project_id FROM agent_session WHERE agent_id = ?`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []string
	for rows.Next() {
		var project string
		if err := rows.Scan(&project); err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}
