package programming

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	maxCommands          = 3
	eslintConfigurations = "eslint.config.js|eslint.config.mjs|eslint.config.cjs|eslint.config.ts|.eslintrc.js|.eslintrc.cjs|.eslintrc.json|.eslintrc.yml|.eslintrc.yaml|.eslintrc"
)

type command struct {
	words    string
	marker   string
	fileOnly bool
}

type formatter struct{ preview, write string }

var checkers = map[string][]command{
	"c":           {{words: "clang -fsyntax-only {path}", fileOnly: true}, {words: "gcc -fsyntax-only {path}", fileOnly: true}},
	"cpp":         {{words: "clang++ -fsyntax-only {path}", fileOnly: true}, {words: "g++ -fsyntax-only {path}", fileOnly: true}},
	"csharp":      {{words: "dotnet build --no-restore"}},
	"css":         {{words: "stylelint {path}"}},
	"dart":        {{words: "dart analyze {path}"}},
	"dockerfile":  {{words: "hadolint {path}", fileOnly: true}},
	"go":          {{words: "go vet -C {module} {packages}", marker: "go.mod"}, {words: "gofmt -e -l {path}"}},
	"java":        {{words: "mvn -o -q -f {module} compile", marker: "pom.xml"}, {words: "gradle --offline -p {module} compileJava", marker: "build.gradle|build.gradle.kts"}},
	"javascript":  {{words: "eslint {path}", marker: eslintConfigurations}, {words: "node --check {path}", fileOnly: true}},
	"json":        {{words: "jq empty {path}", fileOnly: true}},
	"kotlin":      {{words: "ktlint {path}", fileOnly: true}},
	"lua":         {{words: "luacheck {path}"}, {words: "luac -p {path}", fileOnly: true}},
	"markdown":    {{words: "markdownlint {path}"}},
	"php":         {{words: "phpstan analyse {path}"}, {words: "php -l {path}", fileOnly: true}},
	"python":      {{words: "pyright {path}"}, {words: "mypy {path}"}, {words: "ruff check {path}"}, {words: "python3 -m py_compile {path}", fileOnly: true}},
	"ruby":        {{words: "rubocop {path}"}, {words: "ruby -c {path}", fileOnly: true}},
	"rust":        {{words: "cargo check --offline --manifest-path {marker}", marker: "Cargo.toml"}},
	"scala":       {{words: "scalac -Ystop-after:typer {path}", fileOnly: true}},
	"shellscript": {{words: "shellcheck {path}", fileOnly: true}, {words: "bash -n {path}", fileOnly: true}},
	"swift":       {{words: "swift build --package-path {module}", marker: "Package.swift"}, {words: "swiftc -typecheck {path}", fileOnly: true}},
	"typescript":  {{words: "tsc --noEmit -p {module}", marker: "tsconfig.json"}, {words: "eslint {path}", marker: eslintConfigurations}},
	"yaml":        {{words: "yamllint {path}"}},
	"zig":         {{words: "zig ast-check {path}", fileOnly: true}},
}

var formatters = map[string][]formatter{
	"cpp":         {{"clang-format {path}", "clang-format -i {path}"}},
	"csharp":      {{"dotnet format --no-restore --verify-no-changes --include {path}", "dotnet format --no-restore --include {path}"}},
	"dart":        {{"dart format --output=show {path}", "dart format {path}"}},
	"elixir":      {{"mix format --check-formatted {path}", "mix format {path}"}},
	"go":          {{"gofmt -d {path}", "gofmt -w {path}"}},
	"java":        {{"google-java-format {path}", "google-java-format -i {path}"}},
	"kotlin":      {{"ktlint {path}", "ktlint -F {path}"}},
	"lua":         {{"stylua --check {path}", "stylua {path}"}},
	"nix":         {{"nixfmt --check {path}", "nixfmt {path}"}},
	"php":         {{"php-cs-fixer fix --dry-run --diff {path}", "php-cs-fixer fix {path}"}},
	"python":      {{"ruff format --diff {path}", "ruff format {path}"}, {"black --diff {path}", "black {path}"}},
	"ruby":        {{"rubocop {path}", "rubocop -a {path}"}},
	"rust":        {{"rustfmt --check {path}", "rustfmt {path}"}},
	"scala":       {{"scalafmt --test {path}", "scalafmt {path}"}},
	"shellscript": {{"shfmt -d {path}", "shfmt -w {path}"}},
	"swift":       {{"swift format {path}", "swift format -i {path}"}},
	"terraform":   {{"terraform fmt -write=false -diff {path}", "terraform fmt {path}"}},
	"toml":        {{"taplo fmt --check --diff {path}", "taplo fmt {path}"}},
	"typescript":  {{"prettier {path}", "prettier --write {path}"}},
	"zig":         {{"zig fmt --check {path}", "zig fmt {path}"}},
}

var toolFamilies = map[string][2]string{
	"javascriptreact": {"typescript", "typescript"}, "typescriptreact": {"typescript", "typescript"}, "javascript": {"javascript", "typescript"},
	"vue": {"typescript", "typescript"}, "svelte": {"", "typescript"}, "astro": {"", "typescript"},
	"css": {"css", "typescript"}, "scss": {"css", "typescript"}, "less": {"css", "typescript"}, "html": {"", "typescript"},
	"json": {"json", "typescript"}, "jsonc": {"", "typescript"}, "yaml": {"yaml", "typescript"}, "markdown": {"markdown", "typescript"},
	"c": {"c", "cpp"}, "objective-c": {"c", "cpp"}, "objective-cpp": {"cpp", "cpp"}, "cuda-cpp": {"", "cpp"},
}

var projectExecutables = []string{"node_modules/.bin", ".venv/bin", "venv/bin", ".venv/Scripts", "venv/Scripts", "vendor/bin"}

type Suggestion struct {
	Commands []string
	Missing  []string
}

func CheckCommands(language, root, path, sample string) Suggestion {
	if family, ok := toolFamilies[language]; ok {
		language = family[0]
	}
	return suggest(checkers[language], root, path, sample)
}

func FormatCommands(language, root, path string, write bool) Suggestion {
	if family, ok := toolFamilies[language]; ok {
		language = family[1]
	}
	var commands []command
	for _, candidate := range formatters[language] {
		words := candidate.preview
		if write {
			words = candidate.write
		}
		commands = append(commands, command{words: words})
	}
	return suggest(commands, root, path, path)
}

func suggest(commands []command, root, path, sample string) Suggestion {
	var found Suggestion
	info, err := os.Stat(path)
	directory := err == nil && info.IsDir()
	for _, candidate := range commands {
		if len(found.Commands) == maxCommands {
			break
		}
		if candidate.fileOnly && directory {
			continue
		}
		module := ""
		if candidate.marker != "" {
			if module = nearest(root, sample, candidate.marker); module == "" {
				continue
			}
		}
		words := strings.Fields(candidate.words)
		program := locate(root, sample, words[0])
		if program == "" {
			if !slices.Contains(found.Missing, words[0]) {
				found.Missing = append(found.Missing, words[0])
			}
			continue
		}
		words[0] = quote(program)
		for i, word := range words[1:] {
			switch word {
			case "{path}":
				word = quote(argument(root, path))
			case "{module}":
				word = quote(argument(root, module))
			case "{marker}":
				word = quote(argument(root, filepath.Join(module, candidate.marker)))
			case "{packages}":
				word = quote(packages(module, path, directory))
			}
			words[i+1] = word
		}
		found.Commands = append(found.Commands, strings.Join(words, " "))
	}
	return found
}

func parentsWithin(root, path string, visit func(string) bool) {
	for directory := filepath.Dir(path); ; directory = filepath.Dir(directory) {
		relative, err := filepath.Rel(root, directory)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || !visit(directory) || relative == "." {
			return
		}
	}
}

func nearest(root, path, markers string) (found string) {
	parentsWithin(root, path, func(directory string) bool {
		for marker := range strings.SplitSeq(markers, "|") {
			if info, err := os.Stat(filepath.Join(directory, marker)); err == nil && !info.IsDir() {
				found = directory
			}
		}
		return found == ""
	})
	return found
}

func locate(root, path, program string) (found string) {
	parentsWithin(root, path, func(directory string) bool {
		for _, folder := range projectExecutables {
			if executable, err := exec.LookPath(filepath.Join(directory, folder, program)); err == nil {
				found = argument(root, executable)
				break
			}
		}
		return found == ""
	})
	if found == "" {
		if _, err := exec.LookPath(program); err == nil {
			return program
		}
	}
	return found
}

func argument(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	if relative = filepath.ToSlash(relative); strings.HasPrefix(relative, "-") {
		return "./" + relative
	}
	return relative
}

func packages(module, path string, directory bool) string {
	if !directory {
		path = filepath.Dir(path)
	}
	relative, err := filepath.Rel(module, path)
	relative = filepath.ToSlash(relative)
	if err != nil || relative == ".." || strings.HasPrefix(relative, "../") {
		relative = "."
	}
	if relative != "." {
		relative = "./" + relative
	}
	if directory {
		return relative + "/..."
	}
	return relative
}

func quote(word string) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@+,", r)
	}
	if word != "" && !strings.ContainsFunc(word, func(r rune) bool { return !plain(r) }) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
