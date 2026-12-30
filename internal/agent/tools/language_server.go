package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

const languageServerDescription = "Query the project's installed language server for semantic code intelligence and refactoring. Prefer it to text search for definitions, references, callers, types, and renames. Actions: definition, declaration, typeDefinition, implementation, references, incomingCalls, outgoingCalls, supertypes, subtypes, hover, signature, completion, symbols (one file), workspaceSymbols (query plus path or language), diagnostics (file or directory), rename (newName), format (file or line range), codeActions (list; kind filters, for example quickfix or source.organizeImports), codeAction (one action, selected by title or kind), status (project languages and their servers). Lines and columns are 1-based and count characters. Point at a symbol with symbol plus line, line plus column, or symbol alone for its declaration in the file. rename, format and codeAction only preview their edits unless apply is true. Incomplete=true means that the server was still indexing: retry before trusting missing results. Without a usable server, definition, declaration, implementation (not in Go), references, incomingCalls, hover, signature, symbols and workspaceSymbols return text matches marked Approximate=true with source \"text search\": check them before relying on them. rename then only previews: it lists every occurrence of the name with its kind (declaration, code, comment) and line, never applies, and leaves you to check and edit each one. Whole-file Go formatting falls back to the built-in Go formatter if the server is unavailable; preview still does not write. Other diagnostics and format errors name the installed commands to run instead. The other actions fail. Servers are never installed automatically and keep running between calls."

const languageServerSDK = "LanguageServer(req LanguageRequest, intent string) (LanguageResult, error); Definition(path string, line int, symbol, intent string) ([]LanguageItem, error); References(path string, line int, symbol, intent string) ([]LanguageItem, error); Implementations(path string, line int, symbol, intent string) ([]LanguageItem, error); Callers(path string, line int, symbol, intent string) ([]LanguageItem, error); Hover(path string, line int, symbol, intent string) (string, error); Symbols(path, intent string) ([]LanguageItem, error); WorkspaceSymbols(path, query, intent string) ([]LanguageItem, error); Diagnostics(path, intent string) ([]LanguageItem, error); RenameSymbol(path string, line int, symbol, newName, intent string) (LanguageResult, error); LanguageRequest{Action, Path, Language string; Line, Column, EndLine, EndColumn int; Symbol, Query, NewName, Kind, Title string; Apply bool; Limit, TimeoutSeconds int}; LanguageResult{Action, Server string; Items []LanguageItem; Count int; Truncated, Incomplete, Approximate, Applied bool; Files []string; Note string}; LanguageItem{Path string; Line, Column, EndLine, EndColumn int; Text, NewText, Name, Kind, Container, Detail, Severity, Source, Code, Message string; Preferred bool; Lines []int}. The slice helpers return an error when results are incomplete or truncated; use LanguageServer to inspect partial results. line 0 finds the symbol's declaration in the file"

const (
	languageServerTimeout  = 60
	languageServerLimit    = 200
	maxDiagnosticDocuments = 50
)

var LanguageServers = func(ctx context.Context, request broker.Request) (broker.Response, error) {
	return broker.Query(ctx, request), nil
}

var languageApproval sync.Mutex

type languageServerArgs struct {
	Action         string `json:"action"`
	Path           string `json:"path"`
	Language       string `json:"language"`
	Line           int    `json:"line"`
	Column         int    `json:"column"`
	EndLine        int    `json:"endLine"`
	EndColumn      int    `json:"endColumn"`
	Symbol         string `json:"symbol"`
	Query          string `json:"query"`
	NewName        string `json:"newName"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	Apply          bool   `json:"apply"`
	Limit          int    `json:"limit"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

func (a languageServerArgs) target() session.Target {
	return session.Target{Line: a.Line, Column: a.Column, EndLine: a.EndLine, EndColumn: a.EndColumn, Symbol: strings.TrimSpace(a.Symbol)}
}

func (a languageServerArgs) mutates() bool {
	return a.Apply && (a.Action == "rename" || a.Action == "format" || a.Action == "codeAction")
}

type languageQuery struct {
	env         *Env
	args        languageServerArgs
	root        string
	languages   config.ProgrammingLanguages
	servers     []string
	items       []session.Item
	files       []string
	notes       []string
	applied     bool
	partial     bool
	truncated   bool
	approximate bool
	denied      bool
}

func QueryLanguageServer(ctx context.Context, root string, arguments json.RawMessage) (any, error) {
	return execLanguageServer(ctx, &Env{ProjRoot: root}, arguments)
}

func execLanguageServer(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var a languageServerArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if env.FileAccess == FileAccessNone {
		return nil, fmt.Errorf("languageServer: Files is none, so the project is not available")
	}
	if a.TimeoutSeconds == 0 {
		a.TimeoutSeconds = languageServerTimeout
	}
	if a.TimeoutSeconds < 1 || a.TimeoutSeconds > 300 {
		return nil, fmt.Errorf("languageServer: timeoutSeconds must be between 1 and 300")
	}
	if a.Limit == 0 {
		a.Limit = languageServerLimit
	}
	if a.Limit < 1 || a.Limit > 2000 {
		return nil, fmt.Errorf("languageServer: limit must be between 1 and 2000")
	}
	root, err := existingRealPath(env.ProjRoot)
	if err != nil {
		return nil, err
	}
	languages, err := config.ReadProgrammingLanguages()
	if err != nil {
		return nil, err
	}
	q := &languageQuery{env: env, args: a, root: root, languages: languages, items: []session.Item{}}
	if err := q.run(ctx); err != nil {
		return nil, fmt.Errorf("languageServer %s: %w", a.Action, err)
	}
	return q.result(), nil
}

func (q *languageQuery) run(ctx context.Context) error {
	switch q.args.Action {
	case "status":
		return q.status(ctx)
	case "diagnostics":
		return q.diagnostics(ctx)
	case "workspaceSymbols":
		return q.workspaceSymbols(ctx)
	case "definition", "declaration", "typeDefinition", "implementation", "references", "incomingCalls", "outgoingCalls",
		"supertypes", "subtypes", "hover", "signature", "completion", "symbols", "rename", "format", "codeActions", "codeAction":
	default:
		return fmt.Errorf("unknown action")
	}
	if q.args.Action == "rename" && strings.TrimSpace(q.args.NewName) == "" {
		return fmt.Errorf("newName is required")
	}
	if q.args.Action == "codeAction" && q.args.Title == "" && q.args.Kind == "" {
		return fmt.Errorf("title or kind is required to select a code action")
	}
	path, err := q.path()
	if err != nil {
		return err
	}
	id, err := q.language(path)
	if err != nil {
		return err
	}
	return q.runSourceAction(ctx, id, path)
}

func (q *languageQuery) unanswered(ctx context.Context, path, id string, response broker.Response, reason error) error {
	if ctx.Err() != nil {
		return reason
	}
	if q.args.Action == "format" || q.args.Action == "diagnostics" {
		if response.Server != "" && !strings.Contains(reason.Error(), "does not support") {
			return reason
		}
		return q.advise(ctx, reason, path, map[string]string{id: path})
	}
	if response.Server != "" {
		return reason
	}
	return q.fallback(ctx, path, id, reason)
}

func (q *languageQuery) path() (string, error) {
	if strings.TrimSpace(q.args.Path) == "" {
		return "", fmt.Errorf("path is required")
	}
	if isChatMedia(q.args.Path) {
		return "", fmt.Errorf("chat:// files have no language server")
	}
	path, err := jailedPath(q.env, q.args.Path)
	if err != nil {
		return "", err
	}
	path = storedPath(q.root, path)
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() && q.args.Action != "diagnostics" {
		return "", fmt.Errorf("%s is a directory; a source file is required", q.args.Path)
	}
	if q.env.ActivateInstructionsFromAbsPath != nil {
		q.env.ActivateInstructionsFromAbsPath(path)
	}
	return path, nil
}

func (q *languageQuery) language(path string) (string, error) {
	if q.args.Language != "" {
		return programming.NormalizeLanguage(q.args.Language), nil
	}
	if id := programming.IdentifyLanguage(path, q.languages); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("the language of %s is unknown; pass language", relPathOrDot(q.root, path))
}

func (q *languageQuery) ask(ctx context.Context, id string, paths ...string) (broker.Response, error) {
	request := broker.Request{
		Action: q.args.Action, Root: q.root, Language: id, Paths: paths, Target: q.args.target(), Query: q.args.Query,
		NewName: strings.TrimSpace(q.args.NewName), Kind: q.args.Kind, Title: q.args.Title, Apply: q.args.Apply,
		TimeoutSeconds: q.args.TimeoutSeconds, Policy: broker.PolicyOf(ctx),
	}
	if request.Policy.Level == "full" {
		if err := usage.Check(ctx, usage.Request{Tool: "languageServer"}); err != nil {
			q.denied = true
			return broker.Response{}, err
		}
	}
	response, err := LanguageServers(ctx, request)
	if err == nil && response.Approval != nil {
		response, err = q.approve(ctx, request)
	}
	if err != nil {
		return response, err
	}
	if response.Error != "" {
		return response, errors.New(response.Error)
	}
	if !slices.Contains(q.servers, response.Server) {
		q.servers = append(q.servers, response.Server)
	}
	q.items = append(q.items, response.Items...)
	q.notes = append(q.notes, response.Notes...)
	q.partial = q.partial || response.Incomplete
	return response, nil
}

func (q *languageQuery) approve(ctx context.Context, request broker.Request) (broker.Response, error) {
	languageApproval.Lock()
	defer languageApproval.Unlock()
	response, err := LanguageServers(ctx, request)
	if err != nil || response.Approval == nil {
		return response, err
	}
	command := response.Approval.Command
	words := make([]string, len(command))
	for i, word := range command {
		words[i] = word
		if word == "" || strings.ContainsAny(word, " \t\"'$`\\;&|<>()") {
			words[i] = strconv.Quote(word)
		}
	}
	arguments, err := json.Marshal(map[string]any{"command": strings.Join(words, " "), "intent": "Start the " + filepath.Base(command[0]) + " language server"})
	if err != nil {
		return response, err
	}
	if err := usage.Check(ctx, usage.Request{
		Tool: "languageServer", Arguments: arguments, ToolCallID: q.env.ParentToolCallID, ParentTool: q.env.ParentToolName, Host: response.Approval.Host,
	}); err != nil {
		q.denied = true
		return response, fmt.Errorf("start language server: %w", err)
	}
	request.Approved = true
	response, err = LanguageServers(ctx, request)
	if err == nil && response.Approval != nil {
		err = fmt.Errorf("the language server was not started")
	}
	return response, err
}

func (q *languageQuery) available(ctx context.Context, ids []string) (map[string]broker.Language, error) {
	response, err := LanguageServers(ctx, broker.Request{Action: "status", Root: q.root, Languages: ids})
	if err != nil {
		return nil, err
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	languages := map[string]broker.Language{}
	for _, language := range response.Languages {
		languages[language.ID] = language
	}
	return languages, nil
}

func (q *languageQuery) sources(ctx context.Context, root string, visit func(path, language string) bool) error {
	walk, cancel := context.WithCancel(ctx)
	defer cancel()
	files, err := parallelFileWalk(walk, fileWalkOpts{Root: root, RespectGitignore: true, SkipHidden: true})
	if err != nil {
		return err
	}
	for file := range files {
		if id := programming.IdentifyLanguage(file.AbsPath, q.languages); id != "" && !visit(file.AbsPath, id) {
			break
		}
	}
	return ctx.Err()
}

func (q *languageQuery) workspaceSymbols(ctx context.Context) error {
	if strings.TrimSpace(q.args.Query) == "" {
		return fmt.Errorf("query is required")
	}
	var path string
	var err error
	if strings.TrimSpace(q.args.Path) != "" {
		path, err = q.path()
	} else if wanted := programming.NormalizeLanguage(q.args.Language); wanted != "" {
		err = q.sources(ctx, q.root, func(candidate, id string) bool {
			if id == wanted {
				path = candidate
			}
			return path == ""
		})
		if err == nil && path == "" {
			err = fmt.Errorf("the project has no %s files", wanted)
		}
	} else {
		err = fmt.Errorf("path or language is required to select the server")
	}
	if err != nil {
		return err
	}
	id, err := q.language(path)
	if err != nil {
		return err
	}
	response, err := q.ask(ctx, id, path)
	if err != nil {
		return q.unanswered(ctx, path, id, response, err)
	}
	return nil
}

func (q *languageQuery) diagnostics(ctx context.Context) error {
	path, err := q.path()
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		id, err := q.language(path)
		if err != nil {
			return err
		}
		if response, err := q.ask(ctx, id, path); err != nil {
			return q.unanswered(ctx, path, id, response, err)
		}
		return nil
	}
	groups := map[string][]string{}
	wanted := programming.NormalizeLanguage(q.args.Language)
	if err := q.sources(ctx, path, func(candidate, id string) bool {
		if wanted == "" || id == wanted {
			groups[id] = append(groups[id], candidate)
		}
		return true
	}); err != nil {
		return err
	}
	languages, err := q.available(ctx, slices.Sorted(maps.Keys(groups)))
	if err != nil {
		return err
	}
	var skipped []string
	unchecked := map[string]string{}
	remaining := maxDiagnosticDocuments
	for _, id := range slices.Sorted(maps.Keys(groups)) {
		if !languages[id].Available {
			skipped = append(skipped, id)
			unchecked[id] = slices.Min(groups[id])
			delete(groups, id)
			continue
		}
		slices.Sort(groups[id])
		if len(groups[id]) > remaining {
			groups[id] = groups[id][:remaining]
			q.truncated = true
		}
		remaining -= len(groups[id])
		if len(groups[id]) == 0 {
			delete(groups, id)
		}
	}
	if q.truncated {
		q.notes = append(q.notes, fmt.Sprintf("Only the first %d source files were checked; pass a narrower path.", maxDiagnosticDocuments))
	}
	if len(skipped) > 0 {
		missing := fmt.Errorf("no language server is available for: %s", strings.Join(skipped, ", "))
		if len(groups) > 0 {
			q.notes = append(q.notes, q.advise(ctx, missing, path, unchecked).Error()+".")
		} else {
			return q.advise(ctx, missing, path, unchecked)
		}
	}
	if len(groups) == 0 {
		return fmt.Errorf("no source files in a known language in %s", q.args.Path)
	}
	checked := 0
	var failures []error
	for _, id := range slices.Sorted(maps.Keys(groups)) {
		if _, err := q.ask(ctx, id, groups[id]...); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
			continue
		}
		checked++
	}
	if checked == 0 {
		return errors.Join(failures...)
	}
	for _, failure := range failures {
		q.partial = true
		q.notes = append(q.notes, failure.Error()+".")
	}
	return ctx.Err()
}

func (q *languageQuery) status(ctx context.Context) error {
	counts := map[string]int{}
	if err := q.sources(ctx, q.root, func(_, id string) bool { counts[id]++; return true }); err != nil {
		return err
	}
	ids := slices.Sorted(maps.Keys(counts))
	languages, err := q.available(ctx, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		language := languages[id]
		item := session.Item{Name: id, Kind: "unavailable", Detail: language.Reason, Message: fmt.Sprintf("%d files", counts[id])}
		if language.Available {
			item.Kind, item.Detail = "available", strings.Join(language.Command, " ")
		}
		if language.Running {
			item.Kind = "running"
		}
		q.items = append(q.items, item)
	}
	return nil
}

func (q *languageQuery) result() map[string]any {
	count := len(q.items)
	if count > q.args.Limit {
		q.items = q.items[:q.args.Limit]
		q.truncated = true
	}
	for i := range q.items {
		item := &q.items[i]
		if item.Path == "" || strings.Contains(item.Path, "://") {
			continue
		}
		if _, err := jailedPath(q.env, item.Path); err != nil {
			item.Text = ""
		}
		if pathInside(item.Path, q.root) {
			item.Path = relPathOrDot(q.root, item.Path)
		}
	}
	result := map[string]any{"action": q.args.Action, "items": q.items, "count": count}
	if len(q.servers) > 0 {
		result["server"] = strings.Join(q.servers, ", ")
	}
	if q.truncated {
		result["truncated"] = true
	}
	if q.partial {
		result["incomplete"] = true
		q.notes = append(q.notes, "The server was still working, so results may be missing. Retry for complete results.")
	}
	if q.approximate {
		result["approximate"] = true
	}
	if len(q.files) > 0 {
		result["files"] = q.files
	}
	if q.applied {
		result["applied"] = true
	}
	if len(q.notes) > 0 {
		result["note"] = strings.Join(q.notes, " ")
	}
	return result
}
