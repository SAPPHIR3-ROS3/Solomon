package test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func callVirtualization(t *testing.T, ctx context.Context, env *tools.Env, args map[string]any) (map[string]any, error) {
	t.Helper()
	args["intent"] = "verify virtualization"
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	value, err := tools.Exec(ctx, env, "agent", tooling.Invocation{Name: "virtualization", Args: raw})
	result, _ := value.(map[string]any)
	return result, err
}

func fakeEngines(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script engines")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
printf '%s' "${0##*/}" >> ` + log + `
for word in "$@"; do printf '|%s' "$word" >> ` + log + `; done
printf '\n' >> ` + log + `
case "$1 $2 $3" in
"ps --all"*) printf 'id1\tweb\trunning\tUp 2 hours\tnginx\t80/tcp\n' ;;
"list --all --name") printf 'debian 13\n\nwin\n' ;;
"domstate debian 13"*) printf 'running\n\n' ;;
"domstate win"*) printf 'shut off\n\n' ;;
"list vms "*) printf '"win 11" {11111111-2222-3333-4444-555555555555}\n' ;;
"list systemproperties "*) printf 'API version: 7_1\nDefault machine folder:          %s/VirtualBox VMs\n' "$HOME" ;;
"showvminfo 11111111-2222-3333-4444-555555555555 "*) printf 'name="win 11"\nmemory=4096\ncpus=2\nVMState="poweroff"\n' ;;
"snapshot web list"*) echo 'This machine does not have any snapshots'; exit 1 ;;
"startvm broken "*) echo 'VT-x is not available'; exit 1 ;;
"startvm slow "*) sleep 8 & ;;
"list  ") printf 'Total running VMs: 1\n%s/elsewhere/on.vmx\n' "$HOME" ;;
"clone "*) printf 'displayName = "old"\nmemsize = "512"\n' > "$3" ;;
"-c "*|"-r "*) for last in "$@"; do :; done; : > "$last" ;;
"exec "*) echo failed; exit 7 ;;
"rm "*) echo 'no such container'; exit 1 ;;
esac
`
	for _, name := range []string{"docker", "podman", "virsh", "virt-install", "VBoxManage", "vmrun", "vmware-vdiskmanager"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func engineCalls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestVirtualizationCommands(t *testing.T) {
	log := fakeEngines(t)
	root := canonicalTempDir(t)
	env := &tools.Env{ProjRoot: root, AllowDeferredTools: true}
	if err := os.WriteFile(filepath.Join(root, "disk.qcow2"), []byte("QFI\xfb"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{
			"action": "create", "engine": "docker", "name": "web", "image": "nginx:1", "command": []string{"nginx", "-g", "daemon off;"},
			"env": map[string]string{"B": "2", "A": "1 x"}, "ports": []string{"8080:80", "0.0.0.0:53:53/udp"}, "memoryMB": 256, "cpus": 2, "network": "none",
			"mounts": []map[string]any{{"source": "./site", "target": "/site", "readOnly": true}, {"source": "data", "target": "/data"}}, "args": []string{"--init"},
		}, "docker|run|--detach|--name|web|--network|none|--memory|256m|--cpus|2|--publish|127.0.0.1:8080:80/tcp|--publish|0.0.0.0:53:53/udp|--env|A=1 x|--env|B=2|--mount|type=bind,source=" + root + "/site,target=/site,readonly|--mount|type=volume,source=data,target=/data|--init|nginx:1|nginx|-g|daemon off;"},
		{map[string]any{"action": "remove", "engine": "podman", "name": "web", "force": true, "volumes": true}, ""},
		{map[string]any{"action": "resume", "engine": "podman", "name": "web"}, "podman|unpause|web"},
		{map[string]any{"action": "logs", "engine": "docker", "name": "web", "tail": 5}, "docker|logs|--timestamps|--tail|5|web"},
		{map[string]any{"action": "cli", "engine": "docker", "args": []string{"compose", "up", "-d"}}, "docker|compose|up|-d"},
		{map[string]any{"action": "stop", "engine": "libvirt", "name": "debian 13"}, "virsh|shutdown|debian 13"},
		{map[string]any{"action": "restore", "engine": "libvirt", "name": "win", "snapshot": "clean"}, "virsh|snapshot-revert|win|clean"},
		{map[string]any{"action": "create", "engine": "libvirt", "name": "new", "image": "disk.qcow2", "network": "default"},
			"virt-install|--noautoconsole|--name|new|--memory|2048|--vcpus|2|--osinfo|detect=on,require=off|--disk|path=" + root + "/disk.qcow2|--import|--network|network=default"},
	} {
		_, err := callVirtualization(t, context.Background(), env, test.args)
		calls := engineCalls(t, log)
		if test.want == "" {
			if err == nil || !strings.Contains(err.Error(), "no such container") || calls[len(calls)-1] != "podman|rm|--force|--volumes|web" {
				t.Fatalf("failed removal: %v %q", err, calls)
			}
			continue
		}
		if err != nil || calls[len(calls)-1] != test.want {
			t.Fatalf("%v\ngot  %s\nwant %s\nerr %v", test.args, calls[len(calls)-1], test.want, err)
		}
	}
	result, err := callVirtualization(t, context.Background(), env, map[string]any{"action": "exec", "engine": "docker", "name": "web", "command": []string{"false"}})
	if err != nil || result["exit"] != 7 || result["output"] != "failed\n" {
		t.Fatalf("exec exit code: %v %v", result, err)
	}
	for engine, want := range map[string][]virtualization.Item{
		"docker": {{Engine: "docker", Kind: "container", ID: "id1", Name: "web", State: "running", Detail: "Up 2 hours", Image: "nginx", Ports: "80/tcp"}},
		"libvirt": {
			{Engine: "libvirt", Kind: "vm", Name: "debian 13", State: "running"},
			{Engine: "libvirt", Kind: "vm", Name: "win", State: "shut off"},
		},
	} {
		result, err := callVirtualization(t, context.Background(), env, map[string]any{"action": "list", "engine": engine})
		if err != nil || !slices.Equal(result["items"].([]virtualization.Item), want) {
			t.Fatalf("%s list: %+v %v", engine, result, err)
		}
	}
}

func TestVirtualizationRejectsInvalidRequests(t *testing.T) {
	log := fakeEngines(t)
	root := canonicalTempDir(t)
	outside := canonicalTempDir(t)
	env := &tools.Env{ProjRoot: root, AllowDeferredTools: true}
	for _, args := range []map[string]any{
		{"action": "explode", "engine": "docker"},
		{"action": "start", "engine": "docker"},
		{"action": "start", "name": "web"},
		{"action": "start", "engine": "hyperv", "name": "web"},
		{"action": "start", "engine": "docker", "name": "--all"},
		{"action": "stats", "engine": "docker", "name": "--format=x"},
		{"action": "create", "engine": "docker", "name": "web"},
		{"action": "create", "engine": "docker", "name": "web", "image": "--privileged"},
		{"action": "create", "engine": "docker", "name": "web", "image": "a", "ports": []string{"80"}},
		{"action": "create", "engine": "docker", "name": "web", "image": "a", "mounts": []map[string]any{{"source": outside, "target": "/x"}}},
		{"action": "create", "engine": "docker", "name": "web", "image": "a", "mounts": []map[string]any{{"source": "./a,readonly=false", "target": "/x"}}},
		{"action": "exec", "engine": "docker", "name": "web"},
		{"action": "exec", "engine": "libvirt", "name": "win", "command": []string{"ls"}},
		{"action": "snapshot", "engine": "docker", "name": "web", "snapshot": "one"},
		{"action": "create", "engine": "libvirt", "name": "new", "iso": filepath.Join(outside, "a.iso")},
		{"action": "list", "engine": "docker", "resource": "secrets"},
		{"action": "register", "engine": "docker", "name": "web", "command": []string{"/bin/true"}},
		{"action": "register", "engine": "qemu", "name": "mac"},
		{"action": "register", "engine": "qemu", "name": "mac", "command": []string{"boot.sh"}},
		{"action": "register", "engine": "qemu", "name": "../mac", "command": []string{"/bin/sh"}},
		{"action": "register", "engine": "qemu", "name": "mac", "command": []string{"/bin/sh"}, "image": "a.img"},
		{"action": "stop", "engine": "docker", "name": "web", "timeoutSeconds": -1},
	} {
		if _, err := callVirtualization(t, context.Background(), env, args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if calls := engineCalls(t, log); len(calls) > 0 {
		t.Fatalf("invalid requests reached the engine: %q", calls)
	}
	if _, err := callVirtualization(t, context.Background(), &tools.Env{ProjRoot: root}, map[string]any{"action": "status"}); err == nil {
		t.Fatal("direct call allowed outside orchestrate")
	}
}

func TestVirtualizationPermissions(t *testing.T) {
	log := fakeEngines(t)
	root := canonicalTempDir(t)
	policy := agentpermissions.Active()
	env := &tools.Env{ProjRoot: root, AllowDeferredTools: true, ParentToolName: "orchestrate", ParentToolCallID: "parent"}
	start := map[string]any{"action": "start", "engine": "docker", "name": "web"}
	stop := map[string]any{"action": "stop", "engine": "docker", "name": "web"}
	offline := map[string]any{"action": "create", "engine": "docker", "name": "web", "image": "nginx", "network": "none"}
	for _, test := range []struct {
		usage, web string
		args       map[string]any
		deny       bool
		approvals  []string
		allowed    bool
	}{
		{usage: "read-only", web: "none", args: map[string]any{"action": "list", "engine": "docker"}, allowed: true},
		{usage: "read-only", web: "ask", args: stop},
		{usage: "read-only", web: "ask", args: map[string]any{"action": "logs", "engine": "docker", "name": "web"}},
		{usage: "ask", web: "ask", args: stop},
		{usage: "ask-execution", web: "ask", args: stop, approvals: []string{"docker stop web"}, allowed: true},
		{usage: "ask-execution", web: "ask", args: stop, deny: true, approvals: []string{"docker stop web"}},
		{usage: "ask-execution", web: "ask", args: start, approvals: []string{"docker start web", "direct://docker/web"}, allowed: true},
		{usage: "ask-execution", web: "none", args: start, approvals: []string{"docker start web"}},
		{usage: "ask-execution", web: "none", args: offline, approvals: []string{"docker run --detach --name web --network none nginx"}, allowed: true},
		{usage: "full", web: "ask", args: start, approvals: []string{"direct://docker/web"}, allowed: true},
		{usage: "full", web: "none", args: start},
	} {
		t.Run(fmt.Sprintf("%s/%s/%s/%v", test.usage, test.web, test.args["action"], test.deny), func(t *testing.T) {
			if test.usage == "full" && policy.MaxUsage != "full" {
				t.Skip("this computer does not authorize full usage")
			}
			var approvals []string
			ctx := webaccess.WithPolicy(context.Background(), test.web, func(_ context.Context, req webaccess.Request, _ string) error {
				approvals = append(approvals, req.URL)
				return nil
			})
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: test.usage, Root: root, Files: "workspace", Approve: func(_ context.Context, req usage.Request) error {
				var args struct{ Command, Intent string }
				if err := json.Unmarshal(req.Arguments, &args); err != nil {
					t.Error(err)
				}
				if !req.Host || req.Tool != "virtualization" || req.ToolCallID != "parent" || args.Intent == "" {
					t.Errorf("wrong approval: %+v", req)
				}
				approvals = append(approvals, args.Command)
				if test.deny {
					return fmt.Errorf("denied")
				}
				return nil
			}})
			before := len(engineCalls(t, log))
			_, err := callVirtualization(t, ctx, env, test.args)
			ran := len(engineCalls(t, log)) > before
			if (err == nil) != test.allowed || ran != test.allowed || !slices.Equal(approvals, test.approvals) {
				t.Fatalf("err=%v ran=%v approvals=%q", err, ran, approvals)
			}
		})
	}
}
