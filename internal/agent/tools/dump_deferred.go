package tools

func BuildDeferredToolDump() (string, error) {
	b := &dumpBuilder{}
	for _, tool := range deferredCatalog() {
		switch tool.Name {
		case "createDir":
			b.addBlock(tool.Name, tool.Description, "createDir(path, intent string)")
		case "httpRequest":
			b.addBlock(tool.Name, tool.Description, "httpRequest(url, method string, headers map[string]string, body, bodyBase64 string, timeoutSeconds int, maxBytes int64, intent string)")
		case "stat":
			b.addBlock(tool.Name, tool.Description, "stat(path, intent string)")
		case "copyFile":
			b.addBlock(tool.Name, tool.Description, "copyFile(path, destination, intent string)")
		case "virtualization":
			b.addBlock(tool.Name, tool.Description, "virtualization(action, engine, resource, name, image string, command, args []string, env map[string]string, mounts []{source, target string, readOnly bool}, ports []string, network string, memoryMB, cpus, diskGB int, iso, snapshot string, tail int, force, volumes bool, timeoutSeconds int, intent string)")
		case "ssh":
			b.addBlock(tool.Name, tool.Description, "ssh(host, script, shell string, port int, identity, password, passphrase, sudoPassword string, acceptNewHostKey bool, timeoutSeconds int, intent string)")
		case "requestSecret":
			b.addBlock(tool.Name, tool.Description, "requestSecret(label, intent string)")
		case "fileLock":
			b.addBlock(tool.Name, tool.Description, "fileLock(action string, paths []string, waitSeconds int, intent string)")
		}
	}
	if err := b.add(deepResearchDump, researchStatusDump, createPlanDump, editPlanDump, addTodoDump, todoListDump, checkTodoDump, removeTodoDump, checkPlanDump, deletePlanDump); err != nil {
		return "", err
	}
	b.addBlock("analyzePDFFast", analyzePDFFastDescription, "AnalyzePDFFast(path, intent string) (json.RawMessage, error)")
	b.addBlock("analyzePDFFull", analyzePDFFullDescription, "AnalyzePDFFull(path, intent string) (json.RawMessage, error)")
	b.addBlock("readPDFPage", readPDFPageDescription, "ReadPDFPage(path string, page int, includeImage bool, intent string) (json.RawMessage, error)")
	b.addBlock("readPDFPages", readPDFPagesDescription, "ReadPDFPages(path string, firstPage, lastPage int, includeImage bool, intent string) (json.RawMessage, error)")
	b.addBlock("editPDFPages", editPDFPagesDescription, "EditPDFPages(outputPath string, sources []PDFPageSource, intent string) (PDFEditResult, error)")
	b.addBlock("mergePDFs", mergePDFsDescription, "MergePDFs(outputPath string, paths []string, intent string) (PDFEditResult, error)")
	b.addBlock("deletePDFPages", deletePDFPagesDescription, "DeletePDFPages(path, outputPath string, pages []int, intent string) (PDFEditResult, error)")
	b.addBlock("annotatePDF", annotatePDFDescription, "AnnotatePDF(path, outputPath string, page int, kind string, rect []float32, text, intent string) (PDFEditResult, error)")
	b.addBlock("extractPDFImages", extractPDFImagesDescription, "ExtractPDFImages(path, outputDir string, firstPage, lastPage int, intent string) (PDFImageResult, error)")
	b.addBlock("searchInPDF", searchInPDFDescription, "SearchInPDF(path, query string, limit int, fuzzy bool, intent string) (json.RawMessage, error)")
	b.addBlock("readBigMedia", readBigMediaDescription, "ReadBigMedia(path, intent string) (ReadResult, error)")
	b.addBlock("readVideo", readVideoDescription, "ReadVideo(path string, start, end float64, intent string) (ReadResult, error)")
	b.addBlock("transcribeVideo", transcribeVideoDescription, "TranscribeVideo(path string, start, end float64, intent string) (string, error)")
	b.addBlock("generateImage", generateImageDescription, "GenerateImage(req ImageRequest, intent string) (ImageResult, error)")
	b.addBlock("cropImage", cropImageDescription, "CropImage(req CropRequest, intent string) (CropResult, error)")
	b.addBlock("createWidget", createWidgetDescription, "CreateWidget(req WidgetRequest, intent string) (Widget, error)")
	for _, tool := range visualTools {
		b.addBlock(tool.name, tool.description, tool.sdkCall)
	}
	b.addBlock("listWidgets", listWidgetsDescription, "ListWidgets(intent string) (Widgets, error)")
	b.addBlock("exportMedia", exportMediaDescription, "ExportMedia(req ExportRequest, intent string) (ExportResult, error)")
	b.addBlock("generateVideo", generateVideoDescription, "GenerateVideo(req VideoRequest, intent string) (VideoResult, error)")
	b.addBlock("listVideoModels", listVideoModelsDescription, "ListVideoModels(intent string) (VideoModels, error)")
	b.addBlock("listImageModels", listImageModelsDescription, "ListImageModels(intent string) (ImageModels, error)")
	if err := b.add(readFileDump, findDump, listDirDump, treeDump); err != nil {
		return "", err
	}
	if err := appendEditFileDump(b); err != nil {
		return "", err
	}
	b.addBlock("languageServer", languageServerDescription, "languageServer(action, path, language string, line, column, endLine, endColumn int, symbol, query, newName, kind, title string, apply bool, limit, timeoutSeconds int, intent string)")
	if err := b.add(fetchWebDump, webSearchDump); err != nil {
		return "", err
	}
	appendSavedChatsDump(b)
	appendMemoryDump(b)
	return b.String(), nil
}

func BuildPlanningNativeToolDump() (string, error) {
	b := &dumpBuilder{}
	if err := b.add(buildPlanDump); err != nil {
		return "", err
	}
	return b.String(), nil
}
