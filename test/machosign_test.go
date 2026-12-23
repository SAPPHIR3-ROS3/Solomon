package test

import (
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc/machosign"
)

// The Go linker signs arm64 programs itself and leaves amd64 ones unsigned:
// both get the hardened runtime.
func TestMacDaemonIsSignedWithTheHardenedRuntime(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	if err := os.WriteFile(source, []byte("package main\n\nfunc main() { println(\"runs\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			path := filepath.Join(dir, arch)
			build := exec.Command("go", "build", "-o", path, source)
			build.Env = append(os.Environ(), "GOOS=darwin", "GOARCH="+arch, "CGO_ENABLED=0")
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			// A second signature replaces the first.
			for range 2 {
				if err := machosign.Harden(path, "org.solomon.test"); err != nil {
					t.Fatal(err)
				}
				checkSignature(t, path)
			}
			if runtime.GOOS != "darwin" {
				return
			}
			if output, err := exec.Command("/usr/bin/codesign", "--verify", "--strict", path).CombinedOutput(); err != nil {
				t.Fatalf("codesign: %v\n%s", err, output)
			}
			if arch == runtime.GOARCH {
				if output, err := exec.Command(path).CombinedOutput(); err != nil || string(output) != "runs\n" {
					t.Fatalf("run: %v %q", err, output)
				}
			}
		})
	}
	if err := machosign.Harden(source, "x"); err == nil {
		t.Fatal("a text file was signed")
	}
}

func checkSignature(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	offset, count := 0, 0
	for _, load := range file.Loads {
		if raw := load.Raw(); binary.LittleEndian.Uint32(raw) == 0x1d {
			offset = int(binary.LittleEndian.Uint32(raw[8:]))
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d signatures", count)
	}
	directory := data[offset+20:]
	field := func(index int) int { return int(binary.BigEndian.Uint32(directory[index:])) }
	if flags := field(12); flags != 0x10002 {
		t.Fatalf("flags = %#x, want ad-hoc with the hardened runtime", flags)
	}
	if field(32) != offset {
		t.Fatalf("the signature covers %d of %d bytes", field(32), offset)
	}
	hashes := directory[field(16):]
	for page := range field(28) {
		sum := sha256.Sum256(data[page*4096 : min((page+1)*4096, offset)])
		if string(sum[:]) != string(hashes[page*32:(page+1)*32]) {
			t.Fatalf("page %d has a wrong hash", page)
		}
	}
}
