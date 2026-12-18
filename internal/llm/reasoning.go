package llm

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
)

func MessagesForAPI(msgs []chatstore.Message) []chatstore.Message {
	return apitype.MessagesForAPI(msgs)
}
