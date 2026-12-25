package chatstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type legacyHeader struct {
	size     int64
	modified time.Time
	session  *SubSession
}

var legacyHeaders = struct {
	sync.Mutex
	entries map[string]legacyHeader
}{entries: map[string]legacyHeader{}}

func ListSubSessionHeaders(projectHex string) ([]*SubSession, error) {
	directory, err := SubchatsDir(projectHex)
	if err != nil {
		return nil, err
	}
	scheduledDirectory, err := paths.SubagentsDir()
	if err != nil {
		return nil, err
	}
	stored, err := storedAgentHeaders(projectHex)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(stored))
	for _, session := range stored {
		known[session.Origin+"\x00"+session.ID] = true
	}
	result := stored
	for _, source := range []struct{ directory, origin, project string }{
		{directory, SubOriginParent, projectHex},
		{scheduledDirectory, SubOriginScheduled, ""},
	} {
		legacy, err := legacyAgentHeaders(source.directory, source.origin, source.project, known)
		if err != nil {
			return nil, err
		}
		result = append(result, legacy...)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func storedAgentHeaders(project string) ([]*SubSession, error) {
	db, _, err := openChatDatabase()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query("SELECT storage_scope, agent_id, metadata FROM agent_session WHERE storage_scope IN (?, ?)",
		agentScope(project, SubOriginParent), agentScope("", SubOriginScheduled))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*SubSession
	for rows.Next() {
		var scope, id, raw string
		if err := rows.Scan(&scope, &id, &raw); err != nil {
			return nil, err
		}
		session := &SubSession{}
		if json.Unmarshal([]byte(raw), session) != nil {
			continue
		}
		session.ID, session.Origin = id, SubOriginParent
		if scope == agentScope("", SubOriginScheduled) {
			session.Origin = SubOriginScheduled
		}
		result = append(result, session)
	}
	return result, rows.Err()
}

func legacyAgentHeaders(directory, origin, project string, known map[string]bool) ([]*SubSession, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var result []*SubSession
	for _, entry := range entries {
		id, isJSON := strings.CutSuffix(entry.Name(), ".json")
		if entry.IsDir() || !isJSON || id == "activeSubagents" || known[origin+"\x00"+id] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		header := readLegacyHeader(filepath.Join(directory, entry.Name()), info)
		if header == nil {
			continue
		}
		session := *header
		if session.Origin == "" {
			session.Origin = origin
		}
		if session.ProjectHex == "" {
			session.ProjectHex = project
		}
		result = append(result, &session)
	}
	return result, nil
}

func readLegacyHeader(path string, info os.FileInfo) *SubSession {
	legacyHeaders.Lock()
	cached, found := legacyHeaders.entries[path]
	legacyHeaders.Unlock()
	if found && cached.size == info.Size() && cached.modified.Equal(info.ModTime()) {
		return cached.session
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	session := &SubSession{}
	if json.Unmarshal(raw, session) != nil {
		session = nil
	} else {
		session.Messages, session.SysPrompt = nil, ""
	}
	legacyHeaders.Lock()
	defer legacyHeaders.Unlock()
	if len(legacyHeaders.entries) >= 512 {
		clear(legacyHeaders.entries)
	}
	legacyHeaders.entries[path] = legacyHeader{size: info.Size(), modified: info.ModTime(), session: session}
	return session
}
