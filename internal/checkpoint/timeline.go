package checkpoint

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"

type Timeline struct {
	target int
	limits map[string]int
}

func NewTimeline(id *FullCheckpointID, messages []chatstore.Message, branches []chatstore.BranchSegment) Timeline {
	limits := map[string]int{}
	eachCheckpoint(messages, func(seq int, branch string) {
		if last, ok := limits[branch]; !ok || seq > last {
			limits[branch] = seq
		}
	})
	active := map[string]bool{}
	for branch := range limits {
		active[branch] = true
	}
	for _, segment := range branches {
		eachCheckpoint(segment.Messages, func(seq int, branch string) {
			limit := segment.ForkAtInclusive
			if !active[branch] {
				limit = min(limit, seq-1)
			}
			if last, ok := limits[branch]; !ok || limit < last {
				limits[branch] = limit
			}
		})
	}
	limits[id.Suffix] = id.Seq
	return Timeline{target: id.Seq, limits: limits}
}

func (t Timeline) Contains(seq int, branch *string) bool {
	if branch != nil {
		if limit, ok := t.limits[*branch]; ok {
			return seq <= limit
		}
	}
	return seq <= t.target
}

func BranchesContain(branches []chatstore.BranchSegment, seq int, branch *string) bool {
	if branch == nil {
		return false
	}
	for _, segment := range branches {
		first, last, found := 0, 0, false
		eachCheckpoint(segment.Messages, func(value int, key string) {
			if key != *branch {
				return
			}
			if !found {
				first, last, found = value, value, true
			}
			first, last = min(first, value), max(last, value)
		})
		if found && seq >= first && seq <= last {
			return true
		}
	}
	return false
}

func eachCheckpoint(messages []chatstore.Message, visit func(seq int, branch string)) {
	for _, message := range messages {
		if message.CpSeqSet {
			visit(message.CheckpointSeq, message.CheckpointBranchKey)
		}
		for _, call := range message.ToolCalls {
			if call.CpSeqSet {
				visit(call.CheckpointSeq, call.CheckpointBranchKey)
			}
		}
	}
}
