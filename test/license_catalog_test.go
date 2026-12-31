package test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

const licenseRefresh = "run go run ./scripts/licenses"

func licenseCatalog(t *testing.T) licenses.Catalog {
	t.Helper()
	catalog, err := licenses.Load()
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestLicenseCatalogIsComplete(t *testing.T) {
	catalog := licenseCatalog(t)
	groups := []string{licenses.GroupComponent, licenses.GroupGo, licenses.GroupNPM, licenses.GroupCredit}
	for _, entry := range catalog.Entries {
		if entry.Name == "" || entry.License == "" || !slices.Contains(groups, entry.Group) {
			t.Errorf("incomplete entry: %+v", entry)
		}
		if len(catalog.Texts[entry.Text]) < 100 {
			t.Errorf("%s has no full license text", entry.Name)
		}
	}
	headroom := catalog.Find("headroom")
	if len(headroom) != 1 {
		t.Fatalf("headroom entries: %+v", headroom)
	}
	text := catalog.Texts[headroom[0].Text]
	if !strings.Contains(text, "Changes made for Solomon") || !strings.Contains(text, "Apache License") {
		t.Fatal("Headroom needs both its notice and its license")
	}
}

func TestLicenseCatalogListsDirectGoModules(t *testing.T) {
	command := exec.Command("go", "list", "-m", "-f", "{{if not (or .Main .Indirect)}}{{.Path}}{{end}}", "all")
	command.Dir = ".."
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	requireLicenses(t, licenses.GroupGo, strings.Fields(string(output)))
}

func TestLicenseCatalogListsDirectNPMPackages(t *testing.T) {
	var packages []string
	for _, project := range []string{"gui", "integrations/claude", "integrations/cursor"} {
		data, err := os.ReadFile("../" + project + "/package.json")
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct{ Dependencies map[string]string }
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatal(err)
		}
		for name := range manifest.Dependencies {
			packages = append(packages, name)
		}
	}
	requireLicenses(t, licenses.GroupNPM, packages)
}

func requireLicenses(t *testing.T, group string, want []string) {
	t.Helper()
	var got []string
	for _, entry := range licenseCatalog(t).Entries {
		if entry.Group == group {
			got = append(got, entry.Name)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	want = slices.Compact(want)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("%s licenses differ from the direct dependencies; %s\ngot  %v\nwant %v", group, licenseRefresh, got, want)
	}
}

func TestLicenseCatalogIsSortedByLibraryName(t *testing.T) {
	previous := map[string]string{}
	for _, entry := range licenseCatalog(t).Entries {
		name := strings.ToLower(licenses.ShortName(entry.Name))
		if name < previous[entry.Group] {
			t.Errorf("%s is listed after %q; %s", entry.Name, previous[entry.Group], licenseRefresh)
		}
		previous[entry.Group] = name
	}
	for name, want := range map[string]string{
		"github.com/openai/openai-go/v2": "openai-go",
		"@xterm/xterm":                   "xterm",
		"react":                          "react",
		"VS Code grammars":               "VS Code grammars",
	} {
		if got := licenses.ShortName(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestLicenseCatalogFind(t *testing.T) {
	catalog := licenses.Catalog{Entries: []licenses.Entry{
		{Name: "react"}, {Name: "react-dom"}, {Name: "github.com/openai/openai-go/v2"}, {Name: "VS Code grammars"},
	}}
	for query, want := range map[string][]string{
		"React":              {"react"},
		"openai-go":          {"github.com/openai/openai-go/v2"},
		"vs  code":           {"VS Code grammars"},
		"rea":                {"react", "react-dom"},
		"missing":            nil,
		" ":                  nil,
		"openai/openai-go/v": {"github.com/openai/openai-go/v2"},
	} {
		var got []string
		for _, entry := range catalog.Find(query) {
			got = append(got, entry.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", query, got, want)
		}
	}
}

func TestLicenseSlashCommand(t *testing.T) {
	run := func(line string) (string, error) {
		var output bytes.Buffer
		deps := testDeps(nil)
		deps.Out = &output
		err := slash.Dispatch(deps, line)
		return output.String(), err
	}
	list, err := run("/license list")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Architectural credits", "Cortex (LifeOS)", "MemPalace", "Bundled components", "Go modules", "npm packages", "Headroom", "github.com/tetratelabs/wazero", "mermaid"} {
		if !strings.Contains(list, want) {
			t.Errorf("list misses %q", want)
		}
	}
	for _, line := range []string{"/license headroom", "/licenses Headroom", "/license \"headroom\""} {
		text, err := run(line)
		if err != nil || !strings.HasPrefix(text, "Headroom (Apache-2.0)\n") || !strings.Contains(text, "TERMS AND CONDITIONS") {
			t.Errorf("%s: err=%v text=%.80q", line, err, text)
		}
	}
	for line, want := range map[string]string{
		"/license":                 "usage:",
		"/license no-such-project": "no license found",
		"/license codemirror":      "matches",
	} {
		if _, err := run(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err=%v, want %q", line, err, want)
		}
	}
}
