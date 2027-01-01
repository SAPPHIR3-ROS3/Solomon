package tools

import "solomon/internal/chatstore"

func chatPlansDir(projectHex string) (string, error) {
	return chatstore.PlansDir(projectHex)
}
