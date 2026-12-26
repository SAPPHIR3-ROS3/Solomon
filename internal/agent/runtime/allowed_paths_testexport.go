package agentruntime

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"

func (r *Runtime) ClipboardPasteForTest() (string, bool) { return r.replClipboardPasteTag() }

func (r *Runtime) PastedMediaForTest(text string) (string, bool) { return r.replPastedMediaTags(text) }

func SessionAllowedPathsForTest(sess *chatstore.Session) []string {
	return sessionAllowedPaths(sess)
}
