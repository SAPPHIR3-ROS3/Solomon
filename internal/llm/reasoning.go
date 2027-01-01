package llm

import (
	"solomon/internal/chatstore"
	"solomon/internal/llm/apitype"
)

func MessagesForAPI(msgs []chatstore.Message) []chatstore.Message {
	return apitype.MessagesForAPI(msgs)
}
