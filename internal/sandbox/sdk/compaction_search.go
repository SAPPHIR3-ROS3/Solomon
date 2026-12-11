package sdk

func SearchCompaction(query, chatID, intent string) (string, error) {
	raw, err := callTool("searchCompaction", map[string]any{"query": query, "chatId": chatID, "intent": intent})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
