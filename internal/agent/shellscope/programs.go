package shellscope

import (
	"slices"
	"strings"
)

func (a *analyzer) runCurl(args []word) {
	for i, w := range args {
		short := strings.HasPrefix(w.text, "-") && !strings.HasPrefix(w.text, "--")
		switch {
		case (short && strings.HasSuffix(w.text, "o") || w.text == "--output") && i+1 < len(args):
			a.write(args[i+1])
		case short && strings.HasSuffix(w.text, "O") || strings.HasPrefix(w.text, "--remote-name"):
			a.write(word{text: ".", cut: -1})
		case strings.HasPrefix(w.text, "--output="):
			a.scope.Unknown = true
		}
	}
}

func (a *analyzer) runTar(words []word) {
	args := words[1:]
	if len(args) == 0 {
		return
	}
	mode := ""
	for i, w := range args {
		if i == 0 && !strings.HasPrefix(w.text, "--") || strings.HasPrefix(w.text, "-") && !strings.HasPrefix(w.text, "--") {
			mode += strings.TrimPrefix(w.text, "-")
		}
	}
	switch {
	case strings.Contains(mode, "x") || hasFlag(args, "--extract"):
		if target, ok := option(args, "-C", "--directory"); ok {
			a.write(target)
			return
		}
		a.write(word{text: ".", cut: -1})
	case strings.HasPrefix(mode, "t") || hasFlag(args, "--list"):
	default:
		a.unknown(words)
	}
}

func (a *analyzer) runGo(words []word) {
	args := words[1:]
	if len(args) == 0 {
		return
	}
	output, hasOutput := option(args, "-o")
	switch args[0].text {
	case "vet", "list", "doc", "env", "version":
	case "test":
		if slices.ContainsFunc(args, func(w word) bool {
			return strings.Contains(w.text, "update") && strings.HasPrefix(w.text, "-") || w.text == "-c" || strings.Contains(w.text, "profile")
		}) {
			a.unknown(words)
		}
	case "build":
		if !hasOutput && !slices.ContainsFunc(args, func(w word) bool { return strings.HasSuffix(w.text, "...") }) {
			a.unknown(words)
		}
	default:
		a.unknown(words)
	}
	if hasOutput {
		a.write(output)
	}
}

func (a *analyzer) runGit(words []word) {
	args := words[1:]
	for len(args) > 0 && strings.HasPrefix(args[0].text, "-") {
		if slices.Contains([]string{"-C", "-c", "--git-dir", "--work-tree"}, args[0].text) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return
	}
	switch command := args[0].text; {
	case command == "commit":
		a.scope.Commits = true
	case command == "reset":
		if hasFlag(args, "--hard", "--merge", "--keep") {
			a.unknown(words)
		}
	case command == "stash" || command == "worktree":
		if len(args) < 2 || args[1].text != "list" && args[1].text != "show" {
			a.unknown(words)
		}
	case command == "config":
		if !hasFlag(args, "--get", "--get-all", "--list", "-l") {
			a.unknown(words)
		}
	case command == "archive" && hasFlag(args, "-o", "--output"):
		a.unknown(words)
	case slices.ContainsFunc(args, func(w word) bool { return strings.HasPrefix(w.text, "--output") }):
		a.unknown(words)
	case !gitReaders[command]:
		a.unknown(words)
	}
}

func (a *analyzer) runNode(name string, words []word) {
	args := operands(words[1:])
	if len(args) == 0 {
		a.unknown(words)
		return
	}
	command := args[0].text
	if name != "npx" && command == "run" && len(args) > 1 {
		command = args[1].text
	}
	switch {
	case name == "npx" && command == "tsc" && hasFlag(words, "--noEmit"):
	case name == "npx" && command == "eslint" && !hasFlag(words, "--fix"):
	case name != "npx" && (command == "test" || command == "ls" || command == "view" || command == "typecheck"):
	default:
		a.unknown(words)
	}
}
