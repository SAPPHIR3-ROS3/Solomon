package widgets

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"

const maxChatDepth = 32

// RootChat resolves a subchat to the conversation that owns its widgets.
func RootChat(projectHex, chatID string) string {
	id := chatID
	for range maxChatDepth {
		sub, err := chatstore.FindSubSessionByID(projectHex, id)
		if err != nil || sub == nil {
			return id
		}
		next := sub.ParentChatID
		if next == "" {
			next = sub.ParentSubchatID
		}
		if next == "" || next == id {
			return id
		}
		id = next
	}
	return id
}
