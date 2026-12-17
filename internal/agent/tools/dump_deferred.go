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
		case "parallel", "shared":
			b.addBlock(tool.Name, tool.Description, tool.SDKCall)
		}
	}
	if err := appendDeepResearchDump(b); err != nil {
		return "", err
	}
	if err := appendResearchStatusDump(b); err != nil {
		return "", err
	}
	if err := appendCreatePlanDump(b); err != nil {
		return "", err
	}
	if err := appendEditPlanDump(b); err != nil {
		return "", err
	}
	if err := appendBuildPlanDump(b); err != nil {
		return "", err
	}
	if err := appendAddTodoDump(b); err != nil {
		return "", err
	}
	if err := appendTodoListDump(b); err != nil {
		return "", err
	}
	if err := appendCheckTodoDump(b); err != nil {
		return "", err
	}
	if err := appendRemoveTodoDump(b); err != nil {
		return "", err
	}
	if err := appendCheckPlanDump(b); err != nil {
		return "", err
	}
	if err := appendDeletePlanDump(b); err != nil {
		return "", err
	}
	if err := appendShellDump(b); err != nil {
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
	b.addBlock("generateImage", generateImageDescription, "GenerateImage(req ImageRequest, intent string) (ImageResult, error)")
	b.addBlock("cropImage", cropImageDescription, "CropImage(req CropRequest, intent string) (CropResult, error)")
	b.addBlock("createWidget", createWidgetDescription, "CreateWidget(req WidgetRequest, intent string) (Widget, error)")
	b.addBlock("listWidgets", listWidgetsDescription, "ListWidgets(intent string) (Widgets, error)")
	b.addBlock("listImageModels", listImageModelsDescription, "ListImageModels(intent string) (ImageModels, error)")
	if err := appendReadFileDump(b); err != nil {
		return "", err
	}
	if err := appendFindDump(b); err != nil {
		return "", err
	}
	if err := appendListDirDump(b); err != nil {
		return "", err
	}
	if err := appendTreeDump(b); err != nil {
		return "", err
	}
	if err := appendEditFileDump(b); err != nil {
		return "", err
	}
	if err := appendFetchWebDump(b); err != nil {
		return "", err
	}
	if err := appendWebSearchDump(b); err != nil {
		return "", err
	}
	return b.String(), nil
}

func BuildPlanningNativeToolDump() (string, error) {
	b := &dumpBuilder{}
	if err := appendBuildPlanDump(b); err != nil {
		return "", err
	}
	return b.String(), nil
}
