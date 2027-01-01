package agentruntime

import (
	"solomon/internal/filechanges"
)

func (r *Runtime) RecordChatFileChangesForTest(seq int, changes []filechanges.Change, commits []filechanges.Commit) {
	r.recordChatFileChanges(seq, changes, commits, "")
}
func (r *Runtime) PrintChatFileChangesForTest(seq int)      { r.printChatFileChanges(seq) }
func (r *Runtime) SaveTurnFileChangesForTest(seq int) error { return r.saveTurnFileChanges(seq) }
