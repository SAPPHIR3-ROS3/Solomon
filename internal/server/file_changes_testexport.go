package server

import "solomon/internal/chatstore"

func APIChatFromSessionForTest(projectID string, session *chatstore.Session) apiChat {
	return apiChatFromSession(projectID, session, nil)
}
