package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/openai/openai-go/v2"
)

type deferredTool struct {
	Name        string
	Description string
	SDKCall     string
	Mode        string
	SearchTerms string
}

func deferredCatalog() []deferredTool {
	return slices.Concat([]deferredTool{
		cloakDeferredTool(),
		{Name: "createDir", Description: "Create a directory and any missing parents with permission bits 0755 subject to the host umask. Succeeds if the directory already exists; fails if a path component is a file. Does not change permissions of existing directories. Empty directories are not tracked by Git checkpoints.", SDKCall: "CreateDir(path, intent string) error", Mode: "deferred", SearchTerms: "create directory dir folder mkdir parents empty"},
		{Name: "httpRequest", Description: "Use this for raw HTTP(S) APIs, including localhost. It sends requests through Solomon's Web policy without requiring a shell client. With managed Web access, each redirect is checked separately. Returns HTTP status, headers, bounded body and truncation even for non-2xx status codes. Use status to detect API errors. The transport timeout excludes approval waits.", SDKCall: "HTTPRequest(options HTTPRequestOptions, intent string) (HTTPResponse, error); HTTPRequestOptions{URL, Method string; Headers map[string]string; Body, BodyBase64 string; TimeoutSeconds int; MaxBytes int64}; HTTPResponse{URL string; Status int; Headers map[string][]string; Body []byte; Bytes int; Truncated bool}", Mode: "deferred", SearchTerms: "http request api rest get post put patch delete headers json raw network localhost"},
		{Name: "stat", Description: "Inspect file, directory or symlink metadata without reading contents. Missing paths return Exists=false; symlinks are not followed. Returns path, exists, type, size, permission mode and UTC modification time.", SDKCall: "Stat(path, intent string) (FileInfo, error); FileInfo{Path string; Exists bool; Type string; Size int64; Mode uint32; Modified string}", Mode: "deferred", SearchTerms: "stat stats metadata exists size modified permissions file directory symlink"},
		{Name: "copyFile", Description: "Copy a regular file, including binary content, preserving permission bits. Creates parent directories and refuses to overwrite an existing destination. Records the destination in file-change tracking and checkpoints. For move/rename/delete use editFile SDK helpers.", SDKCall: "CopyFile(path, destination, intent string) error; MoveFile(path, destination, intent string) error; RenameFile(path, destination, intent string) error; DeleteFile(path, intent string) error", Mode: "deferred", SearchTerms: "copy file duplicate binary cp move rename delete remove mv rm"},
		{Name: "fileLock", Description: fileLockDescription, SDKCall: fileLockSDK, Mode: "deferred", SearchTerms: "lock unlock reserve claim file folder agents subagents coordinate conflict concurrent edit same shared files who is editing"},
		{Name: "requestSecret", Description: requestSecretDescription, SDKCall: requestSecretSDK, Mode: "deferred", SearchTerms: "ask user password passphrase secret credential key token pin sudo login secure hidden input"},
		{Name: "ssh", Description: sshDescription, SDKCall: sshSDK, Mode: "deferred", SearchTerms: "ssh remote host server connect login run command script password sudo root linux windows powershell openssh"},
		{Name: "virtualization", Description: virtualizationDescription, SDKCall: virtualizationSDK, Mode: "deferred", SearchTerms: virtualizationSearchTerms},
		{Name: "searchCompaction", Description: searchCompactionDescription, SDKCall: "SearchCompaction(query, chatID, intent string) (string, error)", Mode: "both", SearchTerms: "search chat history archived messages before compaction"},
		{Name: "readChat", Description: readChatDescription, SDKCall: "ReadChat(chatID string, tools, stats bool, intent string) (string, error); ReadChatRange(chatID, stream string, from, to int, tools, stats bool, intent string) (string, error)", Mode: "both", SearchTerms: "chat thread conversation transcript history id reference"},
		{Name: "docsRetrieval", Description: "Search embedded Solomon documentation (snippets or full article by path)", SDKCall: "DocsRetrieval(query, intent string) (string, error); DocsSearch(query, intent string) (string, error); DocsArticle(path, intent string) (string, error); DocsRetrievalInfo(query, intent string) (DocsResult, error); DocsSearchInfo(query, intent string) (DocsResult, error); DocsArticleInfo(path, intent string) (DocsResult, error)", Mode: "both", SearchTerms: "docs documentation search article"},
		{Name: "createPlan", Description: "Create a structured plan file with frontmatter and Goal section", SDKCall: "CreatePlan(name, goal, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan create goal"},
		{Name: "editPlan", Description: "Replace the first occurrence of old text in a plan file", SDKCall: "EditPlan(name, oldString, newString, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan edit replace"},
		{Name: "buildPlan", Description: "Prepare structured implementation brief from a plan (no nested run)", SDKCall: "BuildPlan(name, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan build implement"},
		{Name: "addTodo", Description: "Append an open todo as the last line of the plan file", SDKCall: "AddTodo(name, todo, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan todo add"},
		{Name: "todoList", Description: "List open todos for a plan", SDKCall: "TodoList(name, intent string) (map[string]string, error)", Mode: "agent", SearchTerms: "plan todo list"},
		{Name: "checkTodo", Description: "Mark a todo done by SHA1", SDKCall: "CheckTodo(sha1, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan todo check done"},
		{Name: "removeTodo", Description: "Remove a todo line by SHA1", SDKCall: "RemoveTodo(sha1, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan todo remove delete"},
		{Name: "checkPlan", Description: "Inspect plan status and remaining todos or full body", SDKCall: "CheckPlan(name string, full bool, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan status inspect"},
		{Name: "deletePlan", Description: "Delete a plan file", SDKCall: "DeletePlan(name, intent string) (map[string]any, error)", Mode: "agent", SearchTerms: "plan delete remove"},
		{Name: "shell", Description: "Run a command using the selected isolation backend. Use sdk.HTTPRequest for local and remote HTTP APIs. On Windows, a restrictive Web policy requires AppContainer even with Full access and excludes privileged host services. ShellWithPaths declares additional paths within the Files policy. Files attached to this chat are mounted in the sandbox at their absolute paths. HOME points to the real home directory, with its user configuration such as git, gh and ssh, only when Files is user or system; otherwise HOME is an empty temporary directory. Optional trueshell=true selects the host execution path where permitted. Print the result to include it in orchestrate output. StartShell starts a dev server, a watcher or another long-lived process and returns its run ID once its ports answer. The process stays alive between turns, until activeRuns stops it or Solomon closes; runLogs reads its output. List every port it opens and make it listen on localhost: Solomon opens those ports on this computer only, for the browser of the user and for the other commands of this chat. Keep the process in the foreground of the command, without &, nohup or a daemon option. " + shellAuthDiagnostics, SDKCall: "Shell(command, intent string, trueshell ...bool) (string, error); ShellWithTimeout(command, intent string, secs int, trueshell ...bool) (string, error); ShellWithPaths(command, intent string, filePaths []string, timeoutSeconds ...int) (string, error); ShellResult(command, intent string, trueshell ...bool) (ShellOutput, error); ShellResultWithTimeout(command, intent string, secs int, trueshell ...bool) (ShellOutput, error); StartShell(command string, ports []int, intent string, trueshell ...bool) (runID string, err error)", Mode: "deferred", SearchTerms: "shell command bash zsh exec terminal run background async dev server watcher port localhost serve start"},
		{Name: "analyzePDFFast", Description: analyzePDFFastDescription, SDKCall: "AnalyzePDFFast(path, intent string) (json.RawMessage, error)", Mode: "deferred", SearchTerms: "pdf inspect analyze scan security malware javascript attachments statistics pages"},
		{Name: "analyzePDFFull", Description: analyzePDFFullDescription, SDKCall: "AnalyzePDFFull(path, intent string) (json.RawMessage, error)", Mode: "deferred", SearchTerms: "pdf inspect analyze scan security malware javascript attachments statistics pages"},
		{Name: "readPDFPage", Description: readPDFPageDescription, SDKCall: "ReadPDFPage(path string, page int, includeImage bool, intent string) (json.RawMessage, error)", Mode: "deferred", SearchTerms: "read PDF page native text render image vision"},
		{Name: "readPDFPages", Description: readPDFPagesDescription, SDKCall: "ReadPDFPages(path string, firstPage, lastPage int, includeImage bool, intent string) (json.RawMessage, error)", Mode: "deferred", SearchTerms: "read PDF multiple pages range native text render images vision"},
		{Name: "editPDFPages", Description: editPDFPagesDescription, SDKCall: "EditPDFPages(outputPath string, sources []PDFPageSource, intent string) (PDFEditResult, error)", Mode: "deferred", SearchTerms: "assemble extract reorder duplicate PDF pages"},
		{Name: "mergePDFs", Description: mergePDFsDescription, SDKCall: "MergePDFs(outputPath string, paths []string, intent string) (PDFEditResult, error)", Mode: "deferred", SearchTerms: "merge join concatenate PDFs"},
		{Name: "deletePDFPages", Description: deletePDFPagesDescription, SDKCall: "DeletePDFPages(path, outputPath string, pages []int, intent string) (PDFEditResult, error)", Mode: "deferred", SearchTerms: "delete remove omit PDF pages"},
		{Name: "annotatePDF", Description: annotatePDFDescription, SDKCall: "AnnotatePDF(path, outputPath string, page int, kind string, rect []float32, text, intent string) (PDFEditResult, error)", Mode: "deferred", SearchTerms: "annotate PDF highlight add note comment markup page"},
		{Name: "extractPDFImages", Description: extractPDFImagesDescription, SDKCall: "ExtractPDFImages(path, outputDir string, firstPage, lastPage int, intent string) (PDFImageResult, error)", Mode: "deferred", SearchTerms: "extract export save embedded PDF image images png jpeg"},
		{Name: "searchInPDF", Description: searchInPDFDescription, SDKCall: "SearchInPDF(path, query string, limit int, fuzzy bool, intent string) (json.RawMessage, error)", Mode: "deferred", SearchTerms: "search find PDF passage text BM25 fuzzy typo phrases"},
		{Name: "generateImage", Description: generateImageDescription, SDKCall: "GenerateImage(req ImageRequest, intent string) (ImageResult, error)", Mode: "deferred", SearchTerms: "generate create draw make image picture illustration photo edit reference gpt-image dall-e"},
		{Name: "listImageModels", Description: listImageModelsDescription, SDKCall: "ListImageModels(intent string) (ImageModels, error)", Mode: "deferred", SearchTerms: "list image generation models available providers default"},
		{Name: "cropImage", Description: cropImageDescription, SDKCall: "CropImage(req CropRequest, intent string) (CropResult, error)", Mode: "deferred", SearchTerms: "crop image aspect ratio reframe resize trim center 16:9 square portrait landscape"},
		{Name: "createWidget", Description: createWidgetDescription, SDKCall: "CreateWidget(req WidgetRequest, intent string) (Widget, error)", Mode: "deferred", SearchTerms: "widget show display image gallery carousel media embed reply user preview html mockup prototype ui interactive form choice buttons page"},
		{Name: "listWidgets", Description: listWidgetsDescription, SDKCall: "ListWidgets(intent string) (Widgets, error)", Mode: "deferred", SearchTerms: "list widgets gallery embed show again media conversation"},
		{Name: "generateVideo", Description: generateVideoDescription, SDKCall: "GenerateVideo(req VideoRequest, intent string) (VideoResult, error)", Mode: "deferred", SearchTerms: "generate create make video clip movie animation animate image text-to-video image-to-video ai art"},
		{Name: "listVideoModels", Description: listVideoModelsDescription, SDKCall: "ListVideoModels(intent string) (VideoModels, error)", Mode: "deferred", SearchTerms: "list video generation models providers available alternatives price"},
		{Name: "exportMedia", Description: exportMediaDescription, SDKCall: "ExportMedia(req ExportRequest, intent string) (ExportResult, error)", Mode: "deferred", SearchTerms: "export save copy download widget html mockup page generated image images media file files project folder disk"},
		{Name: "readBigMedia", Description: readBigMediaDescription, SDKCall: "ReadBigMedia(path, intent string) (ReadResult, error)", Mode: "deferred", SearchTerms: "read large big oversized image media resize compress 5 MiB vision png jpeg webp gif"},
		{Name: "readVideo", Description: readVideoDescription, SDKCall: "ReadVideo(path string, start, end float64, intent string) (ReadResult, error)", Mode: "deferred", SearchTerms: "read watch see view video movie clip recording screencast frames mp4 mov webm mkv vision storyboard contact sheet"},
		{Name: "transcribeVideo", Description: transcribeVideoDescription, SDKCall: "TranscribeVideo(path string, start, end float64, intent string) (string, error)", Mode: "deferred", SearchTerms: "transcribe transcript speech audio voice words subtitles listen hear spoken video movie clip recording mp4 mov webm mkv"},
		{Name: "readFile", Description: readFileDescription, SDKCall: "ReadFile(path, intent string) (string, error); ReadFileLines(path string, start, end int, intent string) (string, error); ReadFileFromLine(path string, start int, intent string) (string, error); ReadFileUntilLine(path string, end int, intent string) (string, error); ReadFileInfo(path, intent string) (ReadResult, error); ReadFileLinesInfo(path string, start, end int, intent string) (ReadResult, error); ReadFileFromLineInfo(path string, start int, intent string) (ReadResult, error); ReadFileUntilLineInfo(path string, end int, intent string) (ReadResult, error)", Mode: "deferred", SearchTerms: "read file files content text open load image images picture screenshot vision png jpg jpeg webp"},
		{Name: "editFile", Description: "Replace oldString once with newString; empty oldString creates/overwrites; delete=true removes; renameTo moves/renames", SDKCall: "ReplaceInFile(path, oldString, newString, intent string) error; WriteFile(path, content, intent string) error; DeleteFile(path, intent string) error; RenameFile(path, renameTo, intent string) error; EditFile(path, oldString, newString, intent string, delete bool) error; ReplaceInFileResult(path, oldString, newString, intent string) (EditResult, error); WriteFileResult(path, content, intent string) (EditResult, error); DeleteFileResult(path, intent string) (EditResult, error); RenameFileResult(path, renameTo, intent string) (EditResult, error); EditFileResult(path, oldString, newString, intent string, delete bool) (EditResult, error)", Mode: "deferred", SearchTerms: "write edit replace patch file save overwrite"},
		{Name: "find", Description: "Search files by glob (files=true) or content regexp (files=false)", SDKCall: "Find(pattern string, files bool, intent string) (string, error); FindIn(dir, pattern string, files bool, intent string) (string, error); FindTimeout(pattern string, files bool, secs int, intent string) (string, error); FindInTimeout(dir, pattern string, files bool, secs int, intent string) (string, error); FindInfo(pattern string, files bool, intent string) (FindResult, error); Glob(pattern, intent string) ([]string, error); GlobIn(dir, pattern, intent string) ([]string, error); GlobLimit(pattern string, headLimit int, intent string) ([]string, error); GlobTimeout(pattern string, secs int, intent string) ([]string, error); Grep(pattern, intent string) (string, error); GrepIn(dir, pattern, intent string) (string, error); GrepLines(pattern, intent string) ([]GrepLine, error); GrepCountEntries(pattern, intent string) ([]GrepCountEntry, error)", Mode: "deferred", SearchTerms: "glob find grep search pattern files list"},
		{Name: "languageServer", Description: languageServerDescription, SDKCall: languageServerSDK, Mode: "deferred", SearchTerms: "lsp language server code intelligence semantic go to definition references usages callers callees implementations type hierarchy hover documentation symbols outline diagnostics errors lint warnings rename refactor format quickfix organize imports completion signature"},
		{Name: "listDir", Description: "List files and immediate subdirectories in one directory (non-recursive)", SDKCall: "ListDir(path, intent string) ([]ListDirEntry, error); ListDirInfo(path, intent string) (ListDirResult, error)", Mode: "deferred", SearchTerms: "list directory folder ls dir entries files folders"},
		{Name: "tree", Description: "Render ASCII directory tree under a path", SDKCall: "Tree(path, intent string) (string, error); TreeDepth(path string, maxDepth int, intent string) (string, error); TreeInfo(path, intent string) (TreeResult, error)", Mode: "deferred", SearchTerms: "tree directory structure hierarchy folders files ascii"},
		{Name: "fetchWeb", Description: "Fetch URL content as markdown", SDKCall: "FetchWeb(url, intent string) (string, error); FetchWebWithTimeout(url string, secs int, intent string) (string, error); FetchWebInfo(url, intent string) (FetchWebResult, error); FetchWebInfoWithTimeout(url string, secs int, intent string) (FetchWebResult, error)", Mode: "deferred", SearchTerms: "fetch web url http download"},
		{Name: "webSearch", Description: "Web search via configured engine", SDKCall: "WebSearch(query, intent string) (string, error); WebSearchN(query string, maxResults int, intent string) (string, error); WebSearchWithTimeout(query string, secs int, intent string) (string, error); WebSearchEngine(query, engine, intent string) (string, error); WebSearchEngineN(query, engine string, maxResults int, intent string) (string, error); WebSearchEngineTimeout(query, engine string, secs int, intent string) (string, error); WebSearchNTimeout(query string, maxResults, secs int, intent string) (string, error); WebSearchEngineNTimeout(query, engine string, maxResults, secs int, intent string) (string, error); WebSearchInfo(query, intent string) (WebSearchResult, error); WebSearchNInfo(query string, maxResults int, intent string) (WebSearchResult, error); WebSearchWithTimeoutInfo(query string, secs int, intent string) (WebSearchResult, error); WebSearchEngineInfo(query, engine, intent string) (WebSearchResult, error); WebSearchEngineNInfo(query, engine string, maxResults int, intent string) (WebSearchResult, error); WebSearchEngineTimeoutInfo(query, engine string, secs int, intent string) (WebSearchResult, error); WebSearchNTimeoutInfo(query string, maxResults, secs int, intent string) (WebSearchResult, error); WebSearchEngineNTimeoutInfo(query, engine string, maxResults, secs int, intent string) (WebSearchResult, error)", Mode: "deferred", SearchTerms: "web search internet query"},
		{Name: "deepResearch", Description: "Start a background deep research job with structured HTML report", SDKCall: "DeepResearch(query, category, intent string) (map[string]any, error)", Mode: "deferred", SearchTerms: "research deep web report investigation"},
		{Name: "parallel", Description: parallelDescription, SDKCall: "Parallel[T any](n int, fn func(i int) (T, error)) ([]BranchResult[T], error); BranchResult[T]{Value T; Err error; Output string}", Mode: "deferred", SearchTerms: "parallel concurrent concurrency branches fan out simultaneous at once batch speed faster many images requests"},
		{Name: "shared", Description: sharedDescription, SDKCall: "SharedSet(key string, value any) error; SharedGet[T any](key string) (T, bool, error); SharedDelete(key string) error; SharedUpdate[T any](key string, fn func(current T, found bool) (T, error)) error; SharedLock(key string) error; SharedUnlock(key string) error", Mode: "deferred", SearchTerms: "shared memory store state variables between parallel branches atomic update lock unlock mutex counter"},
		{Name: "researchStatus", Description: "Get status of a deep research job by jobId", SDKCall: "ResearchStatus(jobID, intent string) (map[string]any, error)", Mode: "deferred", SearchTerms: "research status job progress report"},
	}, visualDeferredTools(), savedChatsDeferred(), memoryDeferred())
}

func sdkQuickReference() map[string]any {
	return map[string]any{
		"imports":      compile.SDKImportPathsForModel,
		"script_shape": "package main with func main(); compile errors if source is incomplete",
		"stdout":       "fmt.Print/Println/Printf output is captured and returned in orchestrate tool result field output; sdk.Shell return values are not — assign to a variable and fmt.Println it",
		"contract": []string{
			"Import the sandbox SDK only as import \"sdk\"; do not import the canonical internal package path.",
			"Every SDK call that reaches a host tool has a final non-empty intent string; without it, the call is rejected and not executed.",
			"Check every returned error before using the result.",
			"Mutating helpers return only error; their *Result variants return (typedResult, error).",
			mcpArgumentsGuide,
			"In quoted Go strings, regular-expression backslashes must be escaped; raw strings cannot contain a backtick.",
		},
		"pitfalls": []string{
			"Do not embed large file bodies with markdown backticks inside Go raw string literals (`...`); read with sdk.ReadFile, transform in memory, write with sdk.WriteFile or sdk.ReplaceInFile",
			"Host shell commands use sdk.Shell(command, intent), not os/exec — orchestrate runs in WASM (no python3/zsh/bash on PATH)",
			"sdk.Shell returns (string, error); assign output to a variable and fmt.Println it — bare sdk.Shell(...) calls do not appear in orchestrate output",
			"sdk.Grep returns (string, error) — fmt.Println the string; use sdk.GrepLines for structured matches, not range over the string",
			"Every sdk function that performs a tool call requires a final non-empty intent string; without it, the call is rejected and not executed. This includes reads, searches, plans, web, research, shell, and edits",
			"sdk.Parallel branches replay the script up to the Parallel call, so code before it must not depend on anything but SDK results; branches share data only through sdk.Shared* helpers",
		},
		"examples": []string{
			`content, err := sdk.ReadFile("TODO.md", "inspect the todo list")`,
			`r, err := sdk.ReadFileLinesInfo("main.go", 10, 50, "inspect the entrypoint")`,
			`paths, err := sdk.Glob("**/*.go", "find Go files")`,
			`out, err := sdk.Grep("pattern", "find matching source")`,
			`fmt.Println(out)`,
			`lines, err := sdk.GrepLines("pattern", "inspect matching lines")`,
			`entries, err := sdk.ListDir(".", "list the project root")`,
			`tree, err := sdk.Tree("internal", "inspect the internal tree")`,
			`err := sdk.WriteFile("f.txt", "hello", "create file")`,
			`err := sdk.ReplaceInFile("f.md", "old", "new", "replace section")`,
			`out, err := sdk.Shell("wc -m TODO.md", "count characters")`,
			`fmt.Println(out)`,
			`res, err := sdk.ShellResult("go test ./...", "run tests")`,
			`fmt.Println(res.Output)`,
			`result, err := sdk.mcp.search("search remote data", sdk.mcp.search_args{Query: "MCP", Limit: new(5)})`,
			`result, err := sdk.mcp.lookup("tool listed with parameters", map[string]any{"query": "MCP"})`,
			`fmt.Println(len(content))`,
		},
		"script_template": `package main

import (
	"fmt"
	"sdk"
)

func main() {
	out, err := sdk.Shell("pwd", "inspect the workspace")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(out)
}`,
	}
}

const mcpArgumentsGuide = "An MCP tool listed with args_type takes that struct as args: set every required field in the literal; optional scalars and structs are pointers, such as new(5), new(\"text\") or &sdk.mcp.<type>{...}. An MCP tool listed with parameters takes a map[string]any that follows that schema."

func signatureSearchTools(query, intent string) {}

type searchToolsArgs struct {
	Query string `json:"query"`
}

func searchToolsOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("searchTools", "Search deferred tools for orchestrate scripts and connected MCP schemas (MCP.<server>.<tool>). Returns descriptions, SDK signatures for deferred tools, and the arguments of MCP tools; invoke MCP tools from orchestrate with sdk.mcp.<tool>(intent, args), where intent is separate from the remote arguments. "+mcpArgumentsGuide, map[string]any{
		"query": map[string]any{"type": "string", "description": "Search query (matches name, description, and SDK signature text)"},
	}, []string{"query"})
}

var searchToolsDump = toolDump{"searchTools", "Discover deferred tools, SDK signatures for orchestrate scripts, and connected MCP schemas (MCP.<server>.<tool>). Invoke MCP tools from orchestrate with sdk.mcp.<tool>(intent, args); intent is separate from the remote arguments. " + mcpArgumentsGuide, signatureSearchTools}

func execSearchTools(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var a searchToolsArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	q := strings.TrimSpace(a.Query)
	if q == "" {
		return nil, fmt.Errorf("searchTools: query is required")
	}
	qLower := strings.ToLower(q)
	cat := deferredCatalog()
	var hits []deferredTool
	for _, t := range cat {
		if matchDeferred(qLower, t) {
			if t.Name == "shell" {
				t.Description += PermissionDescription(ctx)
			}
			hits = append(hits, t)
		}
	}
	out := formatCatalog(hits)
	appendMCPSearchHits(env, qLower, out)
	return out, nil
}

func matchDeferred(q string, t deferredTool) bool {
	hay := deferredHaystack(t)
	if strings.Contains(hay, q) {
		return true
	}
	words := significantQueryWords(q)
	if len(words) > 0 {
		ok := true
		for _, w := range words {
			if !wordMatchesHay(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
		if matchedSignificantWords(hay, words) >= 2 {
			return true
		}
		if len(words) == 1 && wordMatchesHay(hay, words[0]) {
			return true
		}
	} else if strings.TrimSpace(q) != "" {
		// A query such as "SDK signatures" is intentionally broad: after
		// removing discovery words there is no narrower term to match.
		return true
	}
	re, err := regexp.Compile(q)
	if err != nil {
		return false
	}
	return re.MatchString(hay)
}

var searchStopWords = map[string]struct{}{
	"a": {}, "an": {}, "call": {}, "deferred": {}, "find": {}, "for": {}, "from": {},
	"api": {}, "apis": {}, "function": {}, "functions": {}, "get": {}, "helper": {}, "helpers": {},
	"list": {}, "orchestrate": {}, "result": {}, "results": {}, "return": {}, "returns": {},
	"schema": {}, "schemas": {}, "script": {}, "scripts": {}, "sdk": {}, "signature": {}, "signatures": {},
	"the": {}, "tool": {}, "tools": {}, "use": {}, "using": {}, "via": {},
}

func deferredHaystack(t deferredTool) string {
	return strings.ToLower(t.Name + " " + t.Description + " " + t.SDKCall + " " + t.Mode + " " + t.SearchTerms)
}

func significantQueryWords(q string) []string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(".,:;()[]{}<>\"'/\\`", r)
	})
	out := make([]string, 0, len(words))
	for _, w := range words {
		if _, skip := searchStopWords[w]; skip {
			continue
		}
		out = append(out, w)
	}
	return out
}

func wordMatchesHay(hay, w string) bool {
	if strings.Contains(hay, w) {
		return true
	}
	if strings.HasSuffix(w, "s") && len(w) > 2 {
		if strings.Contains(hay, w[:len(w)-1]) {
			return true
		}
	}
	return false
}

func matchedSignificantWords(hay string, words []string) int {
	n := 0
	for _, w := range words {
		if wordMatchesHay(hay, w) {
			n++
		}
	}
	return n
}

func formatCatalog(items []deferredTool) map[string]any {
	list := make([]map[string]string, 0, len(items))
	for _, t := range items {
		entry := map[string]string{
			"name": t.Name, "description": t.Description, "origin_mode": t.Mode,
		}
		if t.SDKCall != "" {
			entry["sdk_call"] = t.SDKCall
		}
		if t.Name == "cloakBrowser" {
			addCloakCatalog(entry)
		}
		list = append(list, entry)
	}
	return map[string]any{
		"tools": list,
		"count": len(list),
		"sdk":   sdkQuickReference(),
	}
}
