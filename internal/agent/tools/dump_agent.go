package tools

func BuildAgentToolDump() (string, error) {
	b := &dumpBuilder{}
	appendSessionToolDumps(b)
	if err := b.add(docsRetrievalDump, searchSkillDump, installSkillDump, loadSkillDump, searchToolsDump, orchestrateDump, subagentDump, listSubAgentsDump, activeRunsDump, runLogsDump, switchModeDump); err != nil {
		return "", err
	}
	return b.String(), nil
}

func BuildChatToolDump() (string, error) {
	b := &dumpBuilder{}
	appendSessionToolDumps(b)
	appendSavedChatsDump(b)
	appendMemoryDump(b)
	if err := b.add(docsRetrievalDump, fetchWebDump, webSearchDump, deepResearchDump, researchStatusDump, switchModeDump); err != nil {
		return "", err
	}
	return b.String(), nil
}

func appendSessionToolDumps(b *dumpBuilder) {
	appendReadChatDump(b)
	appendSearchCompactionDump(b)
	b.addBlock("customizeUI", customizeUIDescription, `customizeUI(action string, directory string, intent string)`)
	b.addBlock("settings", "Read supported Solomon settings before updating one key with its expected previous value. Only user-requested changes; never edit config via shell/editFile. Changes are persisted and reloaded in the active session before the next model request.", `settings(action string, key string, value any, expected any, intent string)`)
}
