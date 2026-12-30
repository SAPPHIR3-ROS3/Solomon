package test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization/qemu"
)

type externalVM struct {
	t      *testing.T
	env    *tools.Env
	name   string
	folder string
	script string
}

func testVMName() string { return "solomon-test-" + strings.ToLower(rand.Text())[:12] }

func newExternalVM(t *testing.T, options string) externalVM {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Linux integration")
	}
	if err := qemu.Supported(); err != nil {
		t.Skip(err)
	}
	t.Setenv("SOLOMON_HOME", t.TempDir())
	vm := externalVM{t: t, env: &tools.Env{ProjRoot: canonicalTempDir(t), AllowDeferredTools: true}, name: testVMName(), folder: canonicalTempDir(t)}
	if output, err := exec.Command(qemu.Image, "create", "-q", "-f", "qcow2", filepath.Join(vm.folder, "disk.qcow2"), "16M").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	vm.script = filepath.Join(vm.folder, "boot.sh")
	content := "#!/bin/sh\ncd '" + vm.folder + "'\n" + qemu.System + " -name " + vm.name + " -m 64 -display none -nic none -drive file=disk.qcow2,format=qcow2 -daemonize " + options + "\n"
	if err := os.WriteFile(vm.script, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = vm.call("kill", nil) })
	return vm
}

func (v externalVM) call(action string, extra map[string]any) (map[string]any, error) {
	args := map[string]any{"action": action, "engine": "qemu", "name": v.name}
	for key, value := range extra {
		args[key] = value
	}
	return callVirtualization(v.t, context.Background(), v.env, args)
}

func (v externalVM) run(action string, extra map[string]any) string {
	v.t.Helper()
	result, err := v.call(action, extra)
	if err != nil {
		v.t.Fatal(err)
	}
	output, _ := result["output"].(string)
	return output
}

func (v externalVM) state(want string) {
	v.t.Helper()
	if got := virtualizationState(v.t, v.env, "qemu", v.name); got != want {
		v.t.Fatalf("state %q, want %q", got, want)
	}
}

func (v externalVM) launch() {
	v.t.Helper()
	if output, err := exec.Command(v.script).CombinedOutput(); err != nil {
		v.t.Fatalf("%v: %s", err, output)
	}
}

func TestVirtualizationRegisteredVM(t *testing.T) {
	vm := newExternalVM(t, "-serial file:serial.log -qmp unix:qmp.sock,server=on,wait=off -qmp unix:events.sock,server=on,wait=off")
	vm.state("")
	vm.run("register", map[string]any{"command": []string{vm.script}})
	vm.state("stopped")
	if _, err := vm.call("register", map[string]any{"command": []string{vm.script}}); err == nil {
		t.Fatal("registered twice")
	}
	if _, err := vm.call("kill", nil); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("kill of a stopped VM: %v", err)
	}
	vm.run("start", nil)
	vm.state("running")
	if _, err := vm.call("start", nil); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("started twice: %v", err)
	}
	vm.run("pause", nil)
	vm.state("paused")
	vm.run("resume", nil)
	if output := vm.run("cli", map[string]any{"args": []string{"info", "name"}}); strings.TrimSpace(output) != vm.name {
		t.Fatalf("monitor: %q", output)
	}
	if err := os.WriteFile(filepath.Join(vm.folder, "serial.log"), []byte("console text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if output := vm.run("logs", nil); output != "console text\n" {
		t.Fatalf("logs: %q", output)
	}
	vm.run("snapshot", map[string]any{"snapshot": "live"})

	events, err := net.Dial("unix", filepath.Join(vm.folder, "events.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	if _, err := events.Write([]byte(`{"execute":"qmp_capabilities"}`)); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() {
		_, err := vm.call("stop", nil)
		stopped <- err
	}()
	for decoder, event := json.NewDecoder(events), ""; event != "POWERDOWN"; {
		var message struct{ Event string }
		if err := decoder.Decode(&message); err != nil {
			t.Fatal(err)
		}
		event = message.Event
	}
	vm.run("kill", map[string]any{"timeoutSeconds": 20})
	if err := <-stopped; err != nil {
		t.Fatalf("stop interrupted by kill: %v", err)
	}
	vm.state("stopped")

	vm.launch()
	vm.state("running")
	vm.run("remove", nil)
	vm.state("running")
	if _, err := vm.call("remove", map[string]any{"force": true}); err == nil {
		t.Fatal("removed a VM started outside Solomon")
	}
	vm.run("kill", nil)
	vm.state("")
	for _, file := range []string{"boot.sh", "disk.qcow2"} {
		if _, err := os.Stat(filepath.Join(vm.folder, file)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVirtualizationExternalVMControl(t *testing.T) {
	t.Run("chardev", func(t *testing.T) {
		vm := newExternalVM(t, "-chardev socket,id=control,path=qmp.sock,server=on,wait=off -mon chardev=control,mode=control")
		vm.launch()
		vm.run("pause", nil)
		vm.state("paused")
	})
	t.Run("without monitor", func(t *testing.T) {
		vm := newExternalVM(t, "")
		vm.launch()
		vm.state("running")
		if _, err := vm.call("stop", nil); err == nil || !strings.Contains(err.Error(), "-qmp") {
			t.Fatalf("stop without a monitor: %v", err)
		}
		vm.run("kill", nil)
		vm.state("")
	})
	t.Run("wrong name", func(t *testing.T) {
		vm := newExternalVM(t, "")
		other := vm
		other.name = testVMName()
		other.run("register", map[string]any{"command": []string{vm.script}})
		if _, err := other.call("start", nil); err == nil || !strings.Contains(err.Error(), "-name") {
			t.Fatalf("start under another name: %v", err)
		}
	})
	t.Run("foreground command", func(t *testing.T) {
		vm := newExternalVM(t, "")
		vm.run("register", map[string]any{"command": []string{"/bin/sleep", "60"}})
		if _, err := vm.call("start", map[string]any{"timeoutSeconds": 1}); err == nil || !strings.Contains(err.Error(), "-daemonize") {
			t.Fatalf("start of a foreground command: %v", err)
		}
	})
}

func TestVirtualizationSnapshotDisks(t *testing.T) {
	image := func(vm externalVM, name string) {
		if err := os.WriteFile(filepath.Join(vm.folder, name), make([]byte, 256<<10), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fails := func(vm externalVM, action, snapshot, want string) {
		t.Helper()
		if _, err := vm.call(action, map[string]any{"snapshot": snapshot}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q", action, err, want)
		}
		vm.state("running")
	}
	const qmp = " -qmp unix:qmp.sock,server=on,wait=off"
	t.Run("raw firmware variables", func(t *testing.T) {
		vm := newExternalVM(t, "-machine q35 -drive if=pflash,format=raw,readonly=on,file=code.fd -drive if=pflash,format=raw,file=vars.fd"+qmp)
		image(vm, "code.fd")
		image(vm, "vars.fd")
		vm.launch()
		vm.run("snapshot", map[string]any{"snapshot": "clean"})
		if output := vm.run("snapshots", nil); !strings.Contains(output, "clean") || !strings.Contains(output, "disks and memory") || strings.Contains(output, "missing") {
			t.Fatalf("snapshots: %q", output)
		}
		fails(vm, "snapshot", "clean", "already exists")
		fails(vm, "restore", "other", "is not on disk")
		vm.run("restore", map[string]any{"snapshot": "clean"})
		vm.state("running")
		vm.run("deleteSnapshot", map[string]any{"snapshot": "clean"})
		if output := vm.run("snapshots", nil); output != "" {
			t.Fatalf("snapshots after deletion: %q", output)
		}
		fails(vm, "deleteSnapshot", "clean", "no snapshot named")
	})
	t.Run("raw disk", func(t *testing.T) {
		vm := newExternalVM(t, "-drive file=data.img,format=raw,id=data"+qmp)
		image(vm, "data.img")
		vm.launch()
		fails(vm, "snapshot", "clean", "data.img")
	})
	t.Run("without memory", func(t *testing.T) {
		vm := newExternalVM(t, strings.TrimSpace(qmp))
		if output, err := exec.Command(qemu.Image, "snapshot", "-c", "cold", filepath.Join(vm.folder, "disk.qcow2")).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
		vm.launch()
		fails(vm, "restore", "cold", "has no memory")
	})
}
