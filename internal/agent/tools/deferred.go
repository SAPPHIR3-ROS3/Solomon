package tools

func AgentDeferredToolNames() []string {
	return append([]string{
		"deepResearch", "researchStatus", "cloakBrowser",
		"createPlan", "editPlan", "addTodo", "todoList", "checkTodo", "removeTodo", "checkPlan", "deletePlan",
		"shell", "readFile", "readBigMedia", "generateImage", "listImageModels", "generateVideo", "listVideoModels", "cropImage", "createWidget", "listWidgets", "exportMedia", "analyzePDFFast", "analyzePDFFull", "readPDFPage", "readPDFPages", "searchInPDF", "extractPDFImages", "annotatePDF", "editPDFPages", "mergePDFs", "deletePDFPages", "editFile", "languageServer", "find", "listDir", "tree", "fetchWeb", "webSearch",
		"listChats", "searchChats", "queryChats", "chatStats",
	}, visualToolNames()...)
}
