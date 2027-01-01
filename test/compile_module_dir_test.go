package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"solomon/internal/sandbox/compile"
	"solomon/internal/sourcebuild"
)

func TestBuildWASM_desktopPATH(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	goRoot, err := exec.Command(goPath, "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, explicitRoot := range []bool{false, true} {
		name := "installation-fallback"
		if explicitRoot {
			name = "explicit-GOROOT"
		}
		t.Run(name, func(t *testing.T) {
			root := ""
			if explicitRoot {
				root = strings.TrimSpace(string(goRoot))
			}
			t.Setenv("GOROOT", root)
			t.Setenv("PATH", t.TempDir())
			buildScript(t)
		})
	}
}

func TestModuleDir_fromNonModuleCWD(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	root, err := compile.ModuleDir()
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("missing go.mod in %q: %v", root, err)
	}
	if !strings.Contains(string(mod), compile.SolomonModulePath) {
		t.Fatalf("go.mod in %q is not Solomon module: %s", root, mod)
	}
}

func TestBuildWASM_fromNonModuleCWD(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	src := `package main

import "solomon/internal/sandbox/sdk"

func main() {
	_, _ = sdk.Glob("**/*", "list project files")
}
`
	if _, err := compile.BuildWASM(compile.Options{Source: src}); err != nil {
		t.Fatal(err)
	}
}

func TestBuildWASM_usesEmbeddedSDK(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GOPROXY", "off")
	dir, err := compile.SDKModuleDir()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(repoRoot(t), "internal", "sandbox", "sdk")
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		want, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, "internal", "sandbox", "sdk", entry.Name()))
		if err != nil || string(got) != string(want) {
			t.Fatalf("embedded %s differs from its source: %v", entry.Name(), err)
		}
	}
	buildScript(t)

	damaged := filepath.Join(dir, "internal", "sandbox", "sdk", "rpc.go")
	if err := os.WriteFile(damaged, []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "go.mod")); err != nil {
		t.Fatal(err)
	}
	buildScript(t)
	left, err := os.ReadDir(filepath.Dir(dir))
	if err != nil || len(left) != 1 {
		t.Fatalf("SDK cache holds %v: %v", left, err)
	}
}

func TestSDKModuleDir_concurrent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	failures := make(chan error, 8)
	for range cap(failures) {
		go func() {
			_, err := compile.SDKModuleDir()
			failures <- err
		}()
	}
	for range cap(failures) {
		if err := <-failures; err != nil {
			t.Error(err)
		}
	}
}

func TestModulePathCannotBeInstalledByGo(t *testing.T) {
	first, _, _ := strings.Cut(compile.SolomonModulePath, "/")
	if strings.Contains(first, ".") {
		t.Fatalf("go install accepts the module path %s", compile.SolomonModulePath)
	}
	if compile.SolomonModulePath != sourcebuild.ModulePath {
		t.Fatalf("source builds expect module %s, Code Mode %s", sourcebuild.ModulePath, compile.SolomonModulePath)
	}
}

func buildScript(t *testing.T) {
	t.Helper()
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main
import ("fmt"; "sdk")
func main() {
	_, err := sdk.Glob("**/*", "list project files")
	fmt.Println(err)
}
`})
	if err != nil {
		t.Fatal(err)
	}
	if len(wasm) < 4 || string(wasm[:4]) != "\x00asm" {
		t.Fatal("expected a compiled WASM module")
	}
}
