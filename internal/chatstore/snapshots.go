package chatstore

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"

func removeInternalSnapshots(session *Session) bool {
	changed := false
	known := map[string]bool{}
	isInternal := func(name string) bool {
		internal, seen := known[name]
		if !seen {
			internal = filechanges.IsInternalSnapshotPath(name)
			known[name] = internal
		}
		return internal
	}
	for name := range session.FileChanges {
		if isInternal(name) {
			delete(session.FileChanges, name)
			session.FileChangesTouched()
			changed = true
		}
	}
	clean := func(messages []Message) {
		for i := range messages {
			original := messages[i].FileChanges
			first := -1
			for j, change := range original {
				if isInternal(change.Path) {
					first = j
					break
				}
			}
			if first < 0 {
				continue
			}
			changed = true
			kept := append([]FileChangeSummary{}, original[:first]...)
			for _, change := range original[first+1:] {
				if !isInternal(change.Path) {
					kept = append(kept, change)
				}
			}
			messages[i].FileChanges = kept
		}
	}
	clean(session.Messages)
	for i := range session.Branches {
		clean(session.Branches[i].Messages)
	}
	for i := range session.UncompactedRaw {
		clean(session.UncompactedRaw[i].Messages)
	}
	return changed || dropStoredDiffLines(session)
}

func dropStoredDiffLines(session *Session) bool {
	if session == nil {
		return false
	}
	changed := false
	strip := func(messages []Message) {
		for i := range messages {
			for j := range messages[i].FileChanges {
				if len(messages[i].FileChanges[j].AddedLines) == 0 && len(messages[i].FileChanges[j].RemovedLines) == 0 {
					continue
				}
				messages[i].FileChanges[j].AddedLines = nil
				messages[i].FileChanges[j].RemovedLines = nil
				changed = true
			}
		}
	}
	strip(session.Messages)
	for i := range session.Branches {
		strip(session.Branches[i].Messages)
	}
	for i := range session.UncompactedRaw {
		strip(session.UncompactedRaw[i].Messages)
	}
	return changed
}
