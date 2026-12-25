package test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memoryprofile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
)

func TestMemoryProfileDesktopHelper(t *testing.T) {
	childPath := os.Getenv("SOLOMON_MEMORY_TEST_CHILD")
	if childPath == "" {
		return
	}
	if childPath == "none" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	child := memoryProfileHelper(childPath, "none")
	child.Stdin = os.Stdin
	if err := child.Start(); err != nil {
		os.Exit(2)
	}
	fmt.Println(child.Process.Pid)
	_ = child.Wait()
	os.Exit(0)
}

// memoryProfileHelper returns a process that runs until its input closes.
func memoryProfileHelper(path, child string) *exec.Cmd {
	command := exec.Command(path, "-test.run=^TestMemoryProfileDesktopHelper$")
	command.Env = append(os.Environ(), "SOLOMON_MEMORY_TEST_CHILD="+child)
	return command
}

func TestMemoryProfileIsolatesRegisteredDesktopTree(t *testing.T) {
	home := t.TempDir()
	directory := filepath.Join(home, "run", "clients")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	rootPath, webkitPath := filepath.Join(home, "solomon-desktop"), filepath.Join(home, "WebKitWebProcess")
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rootPath, data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(rootPath, webkitPath); err != nil {
		t.Fatal(err)
	}
	unrelated := memoryProfileHelper(webkitPath, "none")
	unrelatedInput, err := unrelated.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := unrelated.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unrelatedInput.Close(); _ = unrelated.Wait() }()
	root := memoryProfileHelper(rootPath, webkitPath)
	output, err := root.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := root.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close(); _ = root.Wait() }()
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() {
		t.Fatal("desktop helper did not start")
	}
	record := memoryprofile.Process{PID: root.Process.Pid, Identity: processidentity.Read(root.Process.Pid), Executable: rootPath, Kind: "desktop"}
	publish := func(record memoryprofile.Process) {
		data, _ := json.Marshal(record)
		if err := os.WriteFile(filepath.Join(directory, "desktop.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	collector := memoryprofile.New(home)
	latest := func() memoryprofile.Sample {
		collector.Sample()
		samples := collector.Report().Samples
		return samples[len(samples)-1]
	}
	sample := latest()
	if sample.Desktop.Processes != 0 || sample.WebKit.Processes != 0 {
		t.Fatal("included unregistered processes")
	}
	publish(record)
	sample = latest()
	if sample.Server.Processes != 1 || sample.Desktop.Processes != 1 || sample.WebKit.Processes != 1 {
		t.Fatalf("scope: %+v", sample)
	}
	record.Identity = "reused-pid"
	publish(record)
	sample = latest()
	if sample.Desktop.Processes != 0 || sample.WebKit.Processes != 0 {
		t.Fatal("accepted stale process identity")
	}
	record.Identity = processidentity.Read(root.Process.Pid)
	record.Executable = filepath.Join(home, "solomon")
	if err := os.WriteFile(record.Executable, nil, 0700); err != nil {
		t.Fatal(err)
	}
	publish(record)
	sample = latest()
	if sample.Desktop.Processes != 0 || sample.WebKit.Processes != 0 {
		t.Fatal("accepted mismatched executable")
	}
}
