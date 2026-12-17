package tools

func AgentDeferredToolNames() []string {
	return []string{
		"deepResearch", "researchStatus", "cloakBrowser",
		"createPlan", "editPlan", "addTodo", "todoList", "checkTodo", "removeTodo", "checkPlan", "deletePlan",
		"shell", "readFile", "readBigMedia", "generateImage", "listImageModels", "cropImage", "createWidget", "listWidgets", "analyzePDFFast", "analyzePDFFull", "readPDFPage", "readPDFPages", "searchInPDF", "extractPDFImages", "annotatePDF", "editPDFPages", "mergePDFs", "deletePDFPages", "editFile", "find", "listDir", "tree", "fetchWeb", "webSearch",
	}
}

func isAgentDeferredTool(name string) bool {
	for _, n := range AgentDeferredToolNames() {
		if n == name {
			return true
		}
	}
	return false
}
