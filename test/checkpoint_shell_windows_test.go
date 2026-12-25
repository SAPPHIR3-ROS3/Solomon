package test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGotoAfterWindowsShellCommands(t *testing.T) {
	shells := map[string][]string{
		"pwsh.exe": {
			`Move-Item a.txt moved.txt`,
			`Rename-Item .\a.txt renamed.txt`,
			`Remove-Item a.txt; Remove-Item -Recurse dir`,
			`Set-Content -Path a.txt -Value changed; "more" >> dir\b.txt`,
			`Copy-Item a.txt dir\copy.txt; New-Item -ItemType Directory new | Out-Null; "x" > new\file.txt`,
			`Get-ChildItem -Recurse -File | ForEach-Object { Set-Content $_.FullName "all" }`,
			`$name = "a" + ".txt"; Remove-Item $name`,
		},
		"cmd.exe": {
			`move a.txt moved.txt`,
			`ren a.txt renamed.txt`,
			`del a.txt & rmdir /s /q dir`,
			`echo changed> a.txt & echo more>> dir\b.txt`,
			`copy a.txt dir\copy.txt & mkdir new & echo x> new\file.txt`,
			`for /r %f in (*.txt) do @echo all> %f`,
		},
	}
	for shell, commands := range shells {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		for _, command := range commands {
			t.Run(shell+" "+command, func(t *testing.T) {
				t.Setenv("SHELL", path)
				c := newEditsChat(t, 0)
				if err := os.Mkdir(filepath.Join(c.root, "dir"), 0o755); err != nil {
					t.Fatal(err)
				}
				c.write(`dir\b.txt`, "line")
				start := c.message()
				before := folderText(t, c.root)
				c.shell(command)
				if after := folderText(t, c.root); after == before {
					t.Fatalf("the command changed nothing: %s", after)
				}
				c.jump("goto", fmt.Sprintf("%d", start))
				after, warned := folderText(t, c.root), strings.Contains(c.out.String(), incompleteUndo)
				t.Logf("restored=%t warned=%t", after == before, warned)
				if after != before && !warned {
					t.Fatalf("the change was neither undone nor reported:\n%s", after)
				}
			})
		}
	}
}

func folderText(t *testing.T, root string) string {
	t.Helper()
	var text strings.Builder
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		fmt.Fprintf(&text, "%s=%q\n", strings.TrimPrefix(path, root), data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return text.String()
}
