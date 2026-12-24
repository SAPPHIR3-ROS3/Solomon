package shellscope

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var readers = nameSet(`: [ [[ ] base64 basename bc break cat chmod chown cksum clear cmp column comm continue cut
	date df diff dig dirname du echo egrep exit expr false fgrep file fold free getent grep head hexdump host hostname
	id jobs journalctl jq kill less locale local ls lsof md5sum mkdir mktemp more nl nproc od paste pgrep ping printenv
	printf ps pwd read readlink realpath return rev rg rmdir seq set sha1sum sha256sum sha512sum shift sleep ss ssh
	stat strings tac tail test top tput tr tree true type ulimit umask uname uniq unset uptime wait wc which whoami xxd yes`)

var gitReaders = nameSet(`add archive blame branch cat-file check-ignore count-objects describe diff diff-index diff-tree
	fetch for-each-ref grep log ls-files ls-remote ls-tree merge-base name-rev push reflog remote rev-list rev-parse
	shortlog show show-ref status tag version`)

var (
	awkWriteRE = regexp.MustCompile(`print[^;}]*[>|]|system\s*\(`)
	durationRE = regexp.MustCompile(`^[0-9.]+[smhd]?$`)
)

func nameSet(names string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}

func (a *analyzer) run(words []word) {
	for len(words) > 0 && slices.Contains([]string{"if", "then", "elif", "else", "fi", "while", "until", "do", "done", "{", "}", "!", "time"}, words[0].text) {
		words = words[1:]
	}
	if len(words) > 0 && words[0].text == "for" {
		if len(words) > 1 {
			delete(a.vars, words[1].text)
		}
		return
	}
	assigned := 0
	for assigned < len(words) && assignmentRE.MatchString(words[assigned].text) {
		assigned++
	}
	if assigned == len(words) {
		for _, w := range words {
			a.assign(w.text, w.cut >= 0)
		}
		return
	}
	words = words[assigned:]
	if words[0].cut >= 0 && words[0].text != "[" && words[0].text != "[[" {
		a.unknown(words)
		return
	}
	a.command(path.Base(words[0].text), words)
}

func (a *analyzer) command(name string, words []word) {
	args := words[1:]
	switch name {
	case "cd", "pushd":
		a.changeDirectory(words)
	case "export", "readonly", "declare":
		for _, w := range args {
			a.assign(w.text, w.cut >= 0)
		}
	case "trap", "bash", "sh", "zsh":
		a.runScript(name, words)
	case "timeout", "nice", "nohup", "stdbuf", "env", "command", "exec", "sudo":
		a.runWrapped(name, words)
	case "read":
		for _, w := range args {
			delete(a.vars, w.text)
		}
	case "xargs":
		a.runXargs(words)
	case "find":
		a.runFind(words)
	case "rm", "unlink", "touch", "truncate", "tee":
		a.writeAll(operands(args))
	case "mv":
		a.writeAll(operands(args))
		if value, ok := option(args, "-t", "--target-directory"); ok {
			a.write(value)
		}
	case "cp", "ln", "install", "rsync", "scp":
		a.writeDestination(args)
	case "sed":
		a.runSed(args)
	case "gofmt", "goimports":
		if hasFlag(args, "-w") {
			a.writeAll(operands(args))
		}
	case "awk", "gawk", "mawk":
		for _, w := range args {
			if awkWriteRE.MatchString(w.text) || strings.HasPrefix(w.text, "-i") {
				a.unknown(words)
			}
		}
	case "sort":
		if value, ok := option(args, "-o", "--output"); ok {
			a.write(value)
		}
	case "curl":
		a.runCurl(args)
	case "tar":
		a.runTar(words)
	case "go":
		a.runGo(words)
	case "git":
		a.runGit(words)
	case "gh":
		for _, w := range args {
			if slices.Contains([]string{"clone", "checkout", "download", "sync"}, w.text) {
				a.unknown(words)
			}
		}
	case "node":
		if !hasFlag(args, "--test") || hasFlag(args, "--test-update-snapshots") {
			a.unknown(words)
		}
	case "npm", "pnpm", "yarn", "npx":
		a.runNode(name, words)
	default:
		if !readers[name] {
			a.unknown(words)
		}
	}
}

func (a *analyzer) writeAll(words []word) {
	for _, w := range words {
		a.write(w)
	}
}

func (a *analyzer) writeDestination(args []word) {
	if value, ok := option(args, "-t", "--target-directory"); ok {
		a.write(value)
		return
	}
	if targets := operands(args); len(targets) > 1 {
		a.write(targets[len(targets)-1])
	}
}

func (a *analyzer) runScript(name string, words []word) {
	args := words[1:]
	if name != "trap" {
		index := slices.IndexFunc(args, func(w word) bool {
			return strings.HasPrefix(w.text, "-") && !strings.HasPrefix(w.text, "--") && strings.HasSuffix(w.text, "c")
		})
		if index < 0 {
			a.unknown(words)
			return
		}
		args = args[index+1:]
	}
	if name == "trap" && len(args) > 0 && (args[0].text == "-" || args[0].text == "") {
		return
	}
	if len(args) == 0 || args[0].dynamic {
		a.unknown(words)
		return
	}
	a.nested(args[0].text)
}

func (a *analyzer) runWrapped(name string, words []word) {
	args := words[1:]
	for len(args) > 0 {
		text := args[0].text
		if name == "command" && (text == "-v" || text == "-V") {
			return
		}
		if !strings.HasPrefix(text, "-") && !(name == "env" && assignmentRE.MatchString(text)) && !(name == "timeout" || name == "nice") {
			break
		}
		if (name == "timeout" || name == "nice") && !strings.HasPrefix(text, "-") && !durationRE.MatchString(text) {
			break
		}
		if name == "sudo" || name == "env" && slices.Contains([]string{"-C", "-S", "--chdir", "--split-string"}, text) {
			a.unknown(words)
			return
		}
		if slices.Contains([]string{"-u", "-k", "-s"}, text) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) > 0 {
		a.run(args)
	}
}

func (a *analyzer) runXargs(words []word) {
	args := words[1:]
	for len(args) > 0 && strings.HasPrefix(args[0].text, "-") {
		if slices.Contains([]string{"-I", "-n", "-P", "-L", "-d", "-s"}, args[0].text) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) > 0 {
		a.run(append(slices.Clone(args), word{cut: 0, dynamic: true}))
	}
}

func (a *analyzer) runFind(words []word) {
	for i, w := range words {
		switch w.text {
		case "-delete", "-fprint", "-fprintf", "-fls":
			a.unknown(words)
			return
		case "-exec", "-execdir", "-ok", "-okdir":
			command := slices.Clone(words[i+1:])
			if end := slices.IndexFunc(command, func(w word) bool { return w.text == ";" || w.text == "+" }); end >= 0 {
				command = command[:end]
			}
			for j := range command {
				if strings.Contains(command[j].text, "{}") {
					command[j] = word{cut: 0, dynamic: true}
				}
			}
			a.run(command)
		}
	}
}

func (a *analyzer) runSed(args []word) {
	inPlace, scripted := false, false
	for _, w := range args {
		flag := w.text
		if strings.HasPrefix(flag, "--in-place") || strings.HasPrefix(flag, "-i") || strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "--") && strings.HasSuffix(flag, "i") {
			inPlace = true
		}
		scripted = scripted || flag == "-e" || flag == "-f" || strings.HasPrefix(flag, "--expression") || strings.HasPrefix(flag, "--file")
	}
	if !inPlace {
		return
	}
	targets := operands(args)
	if !scripted && len(targets) > 0 {
		targets = targets[1:]
	}
	a.writeAll(targets)
}

func operands(args []word) []word {
	var out []word
	for i, w := range args {
		if w.text == "--" && w.cut < 0 {
			return append(out, args[i+1:]...)
		}
		if !strings.HasPrefix(w.text, "-") || w.cut == 0 {
			out = append(out, w)
		}
	}
	return out
}

func hasFlag(args []word, flags ...string) bool {
	return slices.ContainsFunc(args, func(w word) bool { return slices.Contains(flags, w.text) })
}

func option(args []word, flags ...string) (word, bool) {
	for i, w := range args {
		name, value, joined := strings.Cut(w.text, "=")
		if !slices.Contains(flags, name) {
			continue
		}
		if joined {
			if w.cut >= 0 {
				w.cut = max(0, w.cut-len(name)-1)
			}
			return word{text: value, cut: w.cut, dynamic: w.dynamic}, true
		}
		if i+1 < len(args) {
			return args[i+1], true
		}
	}
	return word{}, false
}
