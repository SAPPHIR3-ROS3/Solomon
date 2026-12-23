package tools

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/textual"
)

const (
	maxTextFallbackSize = 2 << 20
	maxTextDescriptions = 5
	maxAdvisedCommands  = 8
)

func (q *languageQuery) fallback(ctx context.Context, path, language string, reason error) error {
	switch q.args.Action {
	case "definition", "declaration", "references", "workspaceSymbols", "rename":
	case "symbols", "hover", "signature", "incomingCalls":
		if !textual.Outlines(language) {
			return reason
		}
	case "implementation":
		if !textual.Inherits(language) {
			return fmt.Errorf("%w. A text search cannot find implementations in %s", reason, language)
		}
	default:
		return reason
	}
	limited, cancel := context.WithTimeout(ctx, time.Duration(q.args.TimeoutSeconds)*time.Second)
	defer cancel()
	text, ok := q.sourceText(path)
	if !ok {
		return reason
	}
	var err error
	switch q.args.Action {
	case "symbols":
		for _, declared := range textual.Declarations(text, language) {
			if !declared.Local {
				q.items = append(q.items, declaredItem(path, declared))
			}
		}
	case "workspaceSymbols":
		err = q.textSymbols(limited, language)
	default:
		var word string
		if word, err = q.word(text, language); err != nil {
			break
		}
		if q.args.Action == "rename" {
			err = q.textRename(limited, path, text, language, word)
		} else {
			err = q.textLocations(limited, path, text, language, word)
		}
	}
	if err != nil {
		return fmt.Errorf("%w (text search was used because %v)", err, reason)
	}
	q.approximate = true
	q.notes = append(q.notes, fmt.Sprintf("Approximate text matches, not semantic results: unrelated symbols with the same name can appear and some results can be missing. The language server was not used: %v.", strings.TrimSuffix(reason.Error(), ".")))
	return nil
}

func (q *languageQuery) sourceText(path string) (string, bool) {
	if _, err := jailedPath(q.env, path); err != nil {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxTextFallbackSize {
		return "", false
	}
	data, err := os.ReadFile(path)
	return string(data), err == nil && utf8.Valid(data)
}

func (q *languageQuery) word(text, language string) (string, error) {
	target := q.args.target()
	word := textual.Word(target.Symbol)
	if target.Line <= 0 {
		if word == "" {
			return "", fmt.Errorf("a line or a symbol is required")
		}
		return word, nil
	}
	lines := strings.Split(text, "\n")
	if target.Line > len(lines) {
		return "", fmt.Errorf("line %d is outside %s", target.Line, q.args.Path)
	}
	line := lines[target.Line-1]
	if word != "" && target.Column > 0 {
		return word, nil
	}
	if word != "" {
		if len(textual.Occurrences(line, word)) == 0 {
			return "", fmt.Errorf("symbol %q is not on line %d: %s", word, target.Line, strings.TrimSpace(line))
		}
		return word, nil
	}
	if q.args.Action == "signature" && target.Column > 0 {
		word = textual.CallAt(line, target.Column)
	}
	if word != "" {
		return word, nil
	}
	if target.Column > 0 {
		word = textual.WordAt(line, target.Column)
	} else if declared := textual.Declarations(line, language); len(declared) > 0 {
		word = declared[0].Name
	}
	if word == "" {
		return "", fmt.Errorf("symbol is required")
	}
	return word, nil
}

func (q *languageQuery) relatedSources(ctx context.Context, language string, visit func(path, language, text string)) error {
	return q.sources(ctx, q.root, func(path, id string) bool {
		if textual.Related(id, language) {
			if text, ok := q.sourceText(path); ok {
				visit(path, id, text)
			}
		}
		return true
	})
}

func (q *languageQuery) textLocations(ctx context.Context, origin, text, language, word string) error {
	typed, callable := false, false
	collect := func(path, id, text string) {
		if !strings.Contains(text, word) {
			return
		}
		switch q.args.Action {
		case "references":
			for _, found := range textual.Occurrences(text, word) {
				q.items = append(q.items, textItem(path, word, found))
			}
			return
		case "incomingCalls":
			for _, caller := range textual.Callers(text, id, word) {
				item := declaredItem(path, caller.Declaration)
				item.Lines = caller.Lines
				q.items = append(q.items, item)
			}
			return
		case "implementation":
			for _, declared := range textual.Declarations(text, id) {
				if declared.Name == word {
					callable = callable || declared.Callable()
					typed = typed || !declared.Callable()
				}
			}
			for _, declared := range textual.Implementations(text, id, word) {
				q.items = append(q.items, declaredItem(path, declared))
			}
			return
		}
		for _, declared := range textual.Declarations(text, id) {
			if declared.Name != word || path != origin && declared.Local || q.args.Action == "signature" && !declared.Callable() {
				continue
			}
			item := declaredItem(path, declared)
			switch q.args.Action {
			case "hover":
				signature, documentation := textual.Describe(text, id, declared)
				item.Detail = strings.TrimSpace(signature + "\n\n" + documentation)
			case "signature":
				item.Name, item.Detail = textual.Describe(text, id, declared)
			}
			q.items = append(q.items, item)
		}
	}
	collect(origin, language, text)
	if err := q.relatedSources(ctx, language, func(path, id, text string) {
		if path != origin {
			collect(path, id, text)
		}
	}); err != nil {
		return err
	}
	if len(q.items) == 0 && callable && !typed {
		return fmt.Errorf("%s is not a type: a text search finds only the types that declare %q as a parent", word, word)
	}
	q.sortByDistance(origin)
	if q.args.Action == "hover" || q.args.Action == "signature" {
		q.nearestDeclarations(origin, word)
	}
	return nil
}

func (q *languageQuery) sortByDistance(origin string) {
	distance := func(path string) int {
		switch {
		case path == origin:
			return 0
		case filepath.Dir(path) == filepath.Dir(origin):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(q.items, func(a, b session.Item) int {
		return cmp.Or(cmp.Compare(distance(a.Path), distance(b.Path)), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
}

func (q *languageQuery) nearestDeclarations(origin, word string) {
	line := q.args.target().Line
	if line > 0 {
		gap := func(item session.Item) int {
			if item.Path != origin || item.Line > line {
				return math.MaxInt
			}
			return line - item.Line
		}
		slices.SortStableFunc(q.items, func(a, b session.Item) int { return cmp.Compare(gap(a), gap(b)) })
		if len(q.items) > 0 && gap(q.items[0]) == 0 {
			q.items = q.items[:1]
		}
	}
	if len(q.items) == 0 {
		q.notes = append(q.notes, fmt.Sprintf("The project has no declaration of %s that a text search can recognize.", word))
	}
	if len(q.items) > maxTextDescriptions {
		q.notes = append(q.notes, fmt.Sprintf("Only the nearest %d of %d declarations of %s are described.", maxTextDescriptions, len(q.items), word))
		q.items = q.items[:maxTextDescriptions]
	}
	if q.args.Action == "signature" && len(q.items) > 0 {
		q.items[0].Preferred = true
	}
}

func (q *languageQuery) textRename(ctx context.Context, origin, text, language, word string) error {
	name := strings.TrimSpace(q.args.NewName)
	if q.args.Apply {
		return fmt.Errorf("a rename based on text is never applied; call LanguageServer with action rename and without apply to preview every occurrence, then check and edit each one")
	}
	if textual.Word(name) != name {
		return fmt.Errorf("newName %q is not a plain name", name)
	}
	if name == word {
		return fmt.Errorf("newName is already the current name")
	}
	kinds := map[string]int{}
	var clashes []string
	collect := func(path, id, text string) {
		usages := textual.Usages(text, id, word)
		for _, usage := range usages {
			item := textItem(path, word, usage.Occurrence)
			item.Text, item.NewText, item.Kind, item.Detail = word, name, usage.Kind, usage.Text
			q.items = append(q.items, item)
			kinds[usage.Kind]++
		}
		shown := path
		if pathInside(path, q.root) {
			shown = relPathOrDot(q.root, path)
		}
		if len(usages) > 0 {
			q.files = append(q.files, shown)
		}
		if len(textual.Occurrences(text, name)) > 0 {
			clashes = append(clashes, shown)
		}
	}
	collect(origin, language, text)
	declared := textual.Declarations(text, language)
	mine := func(local bool) bool {
		return slices.ContainsFunc(declared, func(d textual.Declaration) bool { return d.Name == word && d.Local == local })
	}
	if mine(true) && !mine(false) {
		q.notes = append(q.notes, fmt.Sprintf("%s is a local name, so only this file was searched.", word))
	} else if err := q.relatedSources(ctx, language, func(path, id, text string) {
		if path != origin {
			collect(path, id, text)
		}
	}); err != nil {
		return err
	}
	q.sortByDistance(origin)
	slices.Sort(q.files)
	q.notes = append(q.notes, fmt.Sprintf("Preview only, nothing was changed: %d occurrences of %s in %d files (%d declarations, %d in code, %d in comments). Check that each one is the same symbol, then edit it.", len(q.items), word, len(q.files), kinds["declaration"], kinds["code"], kinds["comment"]))
	if len(clashes) > 0 {
		slices.Sort(clashes)
		q.notes = append(q.notes, fmt.Sprintf("%s is already used in %d files, for example %s.", name, len(clashes), strings.Join(clashes[:min(len(clashes), 5)], ", ")))
	}
	return nil
}

func (q *languageQuery) advise(ctx context.Context, reason error, path string, samples map[string]string) error {
	if q.denied || broker.PolicyOf(ctx).Level == "read-only" {
		return reason
	}
	var commands, missing []string
	for _, language := range slices.Sorted(maps.Keys(samples)) {
		suggestion := programming.CheckCommands(language, q.root, path, samples[language])
		if q.args.Action == "format" {
			suggestion = programming.FormatCommands(language, q.root, path, q.args.Apply)
		}
		for _, command := range suggestion.Commands {
			if !slices.Contains(commands, command) {
				commands = append(commands, command)
			}
		}
		if len(suggestion.Commands) == 0 {
			missing = append(missing, suggestion.Missing...)
		}
	}
	if len(commands) > maxAdvisedCommands {
		commands = commands[:maxAdvisedCommands]
	}
	if len(commands) > 0 {
		return fmt.Errorf("%w. Without a server, use shell from the project root, with its usual approval: %s", reason, strings.Join(commands, " ; or "))
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("%w. None of the usual command line tools is installed either: %s", reason, strings.Join(slices.Compact(missing), ", "))
	}
	return reason
}

func (q *languageQuery) textSymbols(ctx context.Context, language string) error {
	query := strings.ToLower(strings.TrimSpace(q.args.Query))
	if err := q.relatedSources(ctx, language, func(path, id, text string) {
		if !strings.Contains(strings.ToLower(text), query) {
			return
		}
		for _, declared := range textual.Declarations(text, id) {
			if !declared.Local && strings.Contains(strings.ToLower(declared.Name), query) {
				q.items = append(q.items, declaredItem(path, declared))
			}
		}
	}); err != nil {
		return err
	}
	rank := func(name string) int {
		name = strings.ToLower(name)
		switch {
		case name == query:
			return 0
		case strings.HasPrefix(name, query):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(q.items, func(a, b session.Item) int {
		return cmp.Or(cmp.Compare(rank(a.Name), rank(b.Name)), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return nil
}

func textItem(path, word string, found textual.Occurrence) session.Item {
	return session.Item{
		Path: path, Line: found.Line, Column: found.Column, EndLine: found.Line, EndColumn: found.Column + utf8.RuneCountInString(word),
		Text: found.Text, Source: textual.Source,
	}
}

func declaredItem(path string, declared textual.Declaration) session.Item {
	item := textItem(path, declared.Name, declared.Occurrence)
	item.Name, item.Kind, item.Container = declared.Name, declared.Kind, declared.Container
	return item
}
