package agentruntime

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"

func SessionAllowedPathsForTest(sess *chatstore.Session) []string {
	return sessionAllowedPaths(sess)
}
