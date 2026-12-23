package test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLanguageEndpointServesEditorAndTerminal(t *testing.T) {
	root, base := daemonLanguageProject(t)
	project := strings.Repeat("a", 64)
	ask := func(project, origin, arguments string) (int, languageResult, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, base+"/__solomon/language?project="+project, strings.NewReader(arguments))
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		var result languageResult
		var failure struct{ Error string }
		if json.Unmarshal(data, &failure) != nil || json.Unmarshal(data, &result) != nil {
			t.Fatalf("response: %s", data)
		}
		return response.StatusCode, result, failure.Error
	}
	rename := `{"action":"rename","path":"one.fixture","line":1,"column":1,"symbol":"one","newName":"first","apply":true}`
	if status, _, _ := ask(project, "https://untrusted.example", rename); status != http.StatusForbidden {
		t.Fatalf("untrusted origin: %d", status)
	}
	if status, _, _ := ask(strings.Repeat("b", 64), "", rename); status != http.StatusNotFound {
		t.Fatalf("unknown project: %d", status)
	}
	if status, _, _ := ask(project, "", `{`); status != http.StatusBadRequest {
		t.Fatalf("invalid body: %d", status)
	}
	if text := fixtureText(t, root, "one.fixture"); text != "one\n" {
		t.Fatalf("a refused request changed the file: %q", text)
	}
	for _, arguments := range []string{`{"action":"hover","path":"../outside","line":1}`, `{"action":"launch","path":"one.fixture"}`} {
		if status, _, failure := ask(project, "", arguments); status != http.StatusOK || failure == "" {
			t.Fatalf("%s: %d %q", arguments, status, failure)
		}
	}

	editor := openLanguageEditor(t, root, base, "one.fixture", "one\n")
	editor.change(2, "typed\n")
	if reply := editor.request("solomon/synchronize", map[string]any{}); reply != nil {
		t.Fatalf("synchronize: %v", reply)
	}
	if _, hover, failure := ask(project, base, `{"action":"hover","path":"one.fixture","line":1}`); failure != "" || hover.Items[0].Detail != "typed" {
		t.Fatalf("the request missed the editor text: %+v %s", hover, failure)
	}
	if _, _, failure := ask(project, "", rename); !strings.Contains(failure, "unsaved changes") {
		t.Fatalf("rename over unsaved text: %q", failure)
	}
	editor.change(3, "one\n")
	editor.request("solomon/synchronize", map[string]any{})
	if _, result, failure := ask(project, base, rename); failure != "" || !result.Applied || strings.Join(result.Files, " ") != "one.fixture" {
		t.Fatalf("rename: %+v %s", result, failure)
	}
	if text := fixtureText(t, root, "one.fixture"); text != "first\n" {
		t.Fatalf("renamed text: %q", text)
	}
}
