package programming

import (
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

var languageExtensions = map[string][]string{
	"ada":                {".adb", ".ads", ".ada"},
	"asm":                {".asm", ".s", ".nasm"},
	"astro":              {".astro"},
	"awk":                {".awk"},
	"beancount":          {".beancount"},
	"bibtex":             {".bib"},
	"bicep":              {".bicep", ".bicepparam"},
	"c":                  {".c", ".i"},
	"c3":                 {".c3", ".c3i"},
	"cairo":              {".cairo"},
	"clarity":            {".clar"},
	"clojure":            {".clj", ".cljs", ".cljc", ".cljx", ".edn"},
	"cmake":              {".cmake"},
	"codeql":             {".ql", ".qll"},
	"common-lisp":        {".lisp", ".lsp", ".cl", ".asd"},
	"cpp":                {".cpp", ".cppm", ".cc", ".ccm", ".cxx", ".cxxm", ".c++", ".c++m", ".hpp", ".hh", ".hxx", ".h++", ".h", ".ii", ".ino", ".inl", ".ipp", ".ixx", ".tpp", ".txx"},
	"crystal":            {".cr"},
	"csharp":             {".cs", ".csx", ".cake"},
	"css":                {".css"},
	"cuda-cpp":           {".cu", ".cuh"},
	"cue":                {".cue"},
	"d":                  {".d", ".di"},
	"dart":               {".dart"},
	"dockerfile":         {".dockerfile", ".containerfile"},
	"elixir":             {".ex", ".exs", ".heex"},
	"elm":                {".elm"},
	"erlang":             {".erl", ".hrl"},
	"fennel":             {".fnl"},
	"fish":               {".fish"},
	"fortran-fixed-form": {".f", ".for", ".f77"},
	"fortran-free-form":  {".f90", ".f95", ".f03", ".f08"},
	"fsharp":             {".fs", ".fsi", ".fsx", ".fsscript"},
	"gleam":              {".gleam"},
	"glimmer-js":         {".gjs"},
	"glimmer-ts":         {".gts"},
	"glsl":               {".glsl", ".vert", ".frag", ".geom", ".comp", ".tesc", ".tese"},
	"go":                 {".go"},
	"graphql":            {".graphql", ".gql"},
	"haskell":            {".hs", ".lhs"},
	"hcl":                {".hcl"},
	"html":               {".html", ".htm", ".xhtml", ".shtml"},
	"hy":                 {".hy"},
	"java":               {".java", ".jav"},
	"javascript":         {".js", ".mjs", ".cjs", ".es6"},
	"javascriptreact":    {".jsx"},
	"json":               {".json", ".jsonld", ".geojson", ".webmanifest"},
	"jsonc":              {".jsonc", ".babelrc", ".eslintrc", ".swcrc"},
	"jsonnet":            {".jsonnet", ".libsonnet"},
	"julia":              {".jl"},
	"just":               {".just"},
	"kotlin":             {".kt", ".kts"},
	"latex":              {".tex", ".ltx", ".ctx"},
	"lean":               {".lean"},
	"less":               {".less"},
	"lua":                {".lua"},
	"luau":               {".luau"},
	"markdown":           {".md", ".markdown", ".mdown", ".mkd", ".mdc"},
	"mojo":               {".mojo"},
	"moonbit":            {".mbt", ".mbti"},
	"nim":                {".nim", ".nims", ".nimble"},
	"nix":                {".nix"},
	"nushell":            {".nu"},
	"objective-c":        {".m"},
	"objective-cpp":      {".mm"},
	"ocaml":              {".ml", ".mli"},
	"odin":               {".odin"},
	"openscad":           {".scad"},
	"pascal":             {".pas", ".dpr", ".lpr"},
	"perl":               {".pl", ".pm", ".pod", ".psgi", ".t"},
	"php":                {".php", ".php4", ".php5", ".phtml", ".ctp"},
	"pkl":                {".pkl"},
	"prisma":             {".prisma"},
	"prolog":             {".pro", ".prolog"},
	"protobuf":           {".proto"},
	"puppet":             {".pp"},
	"purescript":         {".purs"},
	"python":             {".py", ".pyi", ".pyw", ".ipy", ".gyp", ".gypi"},
	"qml":                {".qml"},
	"r":                  {".r", ".rprofile"},
	"racket":             {".rkt", ".rktl"},
	"ron":                {".ron"},
	"ruby":               {".rb", ".rbi", ".rake", ".gemspec", ".podspec", ".ru"},
	"rust":               {".rs"},
	"scala":              {".scala", ".sc", ".sbt"},
	"scss":               {".scss"},
	"shellscript":        {".sh", ".bash", ".zsh", ".ksh", ".bashrc", ".zshrc", ".profile", ".bash_profile"},
	"solidity":           {".sol"},
	"sql":                {".sql", ".dsql"},
	"svelte":             {".svelte"},
	"swift":              {".swift"},
	"system-verilog":     {".sv", ".svh"},
	"systemd":            {".service", ".socket", ".timer", ".mount", ".target"},
	"templ":              {".templ"},
	"terraform":          {".tf"},
	"terraform-vars":     {".tfvars"},
	"tex":                {".sty", ".cls", ".bbx", ".cbx"},
	"toml":               {".toml"},
	"typescript":         {".ts", ".mts", ".cts"},
	"typescriptreact":    {".tsx"},
	"typespec":           {".tsp"},
	"typst":              {".typ"},
	"v":                  {".v", ".vsh"},
	"vala":               {".vala", ".vapi"},
	"verilog":            {".vh", ".vlg"},
	"vhdl":               {".vhd", ".vhdl"},
	"vue":                {".vue"},
	"wat":                {".wat", ".wast"},
	"wgsl":               {".wgsl"},
	"wikitext":           {".wikitext", ".mediawiki"},
	"xml":                {".xml", ".xsd", ".xsl", ".xslt", ".svg", ".csproj", ".fsproj", ".vbproj", ".props", ".targets", ".xaml"},
	"yaml":               {".yaml", ".yml"},
	"zig":                {".zig", ".zon"},
}

var languageFilenames = map[string]string{
	"brewfile": "ruby", "gemfile": "ruby", "podfile": "ruby", "rakefile": "ruby", "vagrantfile": "ruby",
	"cmakelists.txt": "cmake", "containerfile": "dockerfile", "dockerfile": "dockerfile",
	"compose.yaml": "dockercompose", "compose.yml": "dockercompose", "docker-compose.yaml": "dockercompose", "docker-compose.yml": "dockercompose",
	"commit_editmsg": "git-commit", "justfile": "just", "nginx.conf": "nginx", "sconstruct": "python", "sconscript": "python",
	"pkgbuild": "shellscript", "apkbuild": "shellscript", ".envrc": "shellscript",
}

var languageByExtension = func() map[string]string {
	result := map[string]string{}
	for id, extensions := range languageExtensions {
		for _, extension := range extensions {
			result[extension] = id
		}
	}
	return result
}()

var languageAliases = map[string]string{
	"bash": "shellscript", "c++": "cpp", "c#": "csharp", "docker": "dockerfile", "js": "javascript", "jsx": "javascriptreact",
	"golang": "go", "proto": "protobuf", "py": "python", "rs": "rust", "sh": "shellscript", "shell": "shellscript",
	"ts": "typescript", "tsx": "typescriptreact", "zsh": "shellscript",
}

func NormalizeLanguage(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if alias, ok := languageAliases[id]; ok {
		return alias
	}
	return id
}

func IdentifyLanguage(path string, registered config.ProgrammingLanguages) string {
	name := strings.ToLower(filepath.Base(path))
	if id, ok := languageFilenames[name]; ok {
		return id
	}
	extension := filepath.Ext(name)
	if id, ok := languageByExtension[extension]; ok {
		return id
	}
	if id := strings.TrimPrefix(extension, "."); id != "" {
		if _, ok := registered[id]; ok {
			return id
		}
	}
	return ""
}
