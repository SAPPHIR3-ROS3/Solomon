package embedding

func (m *Model) TokensForTest(text string) []uint32 { return m.tokens.encode(text, MaxTokens) }
