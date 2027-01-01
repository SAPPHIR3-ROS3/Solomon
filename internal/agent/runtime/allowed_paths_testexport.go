package agentruntime

import "solomon/internal/chatstore"

func (r *Runtime) ClipboardPasteForTest() (string, bool) { return r.replClipboardPasteTag() }

func (r *Runtime) PastedMediaForTest(text string) (string, bool) { return r.replPastedMediaTags(text) }

func SessionAllowedPathsForTest(sess *chatstore.Session) []string {
	return sessionAllowedPaths(sess)
}
