package test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization"
)

type machineEngine struct {
	t    *testing.T
	log  string
	home string
	env  *tools.Env
	name string
}

func newMachineEngine(t *testing.T, name string) machineEngine {
	t.Helper()
	log := fakeEngines(t)
	home := canonicalTempDir(t)
	t.Setenv("HOME", home)
	return machineEngine{t, log, home, &tools.Env{ProjRoot: canonicalTempDir(t), AllowDeferredTools: true}, name}
}

func (m machineEngine) call(action, name string, extra map[string]any) (map[string]any, []string, error) {
	m.t.Helper()
	args := map[string]any{"action": action, "engine": m.name, "name": name}
	for key, value := range extra {
		args[key] = value
	}
	before := len(engineCalls(m.t, m.log))
	result, err := callVirtualization(m.t, context.Background(), m.env, args)
	return result, engineCalls(m.t, m.log)[before:], err
}

func (m machineEngine) expect(action, name string, extra map[string]any, want ...string) map[string]any {
	m.t.Helper()
	result, calls, err := m.call(action, name, extra)
	if err != nil || !slices.Equal(calls, want) {
		m.t.Fatalf("%s: %v\ngot  %s\nwant %s", action, err, strings.Join(calls, "\n     "), strings.Join(want, "\n     "))
	}
	return result
}

func TestVirtualizationVirtualBox(t *testing.T) {
	m := newMachineEngine(t, "virtualbox")
	folder := m.home + "/VirtualBox VMs"
	info := "VBoxManage|showvminfo|11111111-2222-3333-4444-555555555555|--machinereadable"
	items := m.expect("list", "", nil, "VBoxManage|list|vms", info)["items"].([]virtualization.Item)
	want := virtualization.Item{Engine: "virtualbox", Kind: "vm", ID: "11111111-2222-3333-4444-555555555555", Name: "win 11", State: "poweroff", CPU: "2", Memory: "4096 MB"}
	if len(items) != 1 || items[0] != want {
		t.Fatalf("list: %+v", items)
	}
	m.expect("start", "win 11", nil, "VBoxManage|startvm|win 11|--type|headless")
	m.expect("stop", "win 11", nil, "VBoxManage|controlvm|win 11|acpipowerbutton")
	m.expect("kill", "win 11", nil, "VBoxManage|controlvm|win 11|poweroff")
	m.expect("restore", "win 11", map[string]any{"snapshot": "clean"}, "VBoxManage|snapshot|win 11|restore|clean")
	m.expect("snapshots", "web", nil, "VBoxManage|snapshot|web|list")
	m.expect("remove", "win 11", nil, "VBoxManage|unregistervm|win 11")
	m.expect("remove", "win 11", map[string]any{"volumes": true}, "VBoxManage|unregistervm|win 11|--delete")
	create := func(name, network string) []string {
		return []string{
			"VBoxManage|list|systemproperties",
			"VBoxManage|createvm|--name|" + name + "|--basefolder|" + folder + "|--ostype|Other_64|--register",
			"VBoxManage|modifyvm|" + name + "|--memory|2048|--cpus|2|--ioapic|on|--boot1|disk|--boot2|dvd|--boot3|none|--boot4|none|--nic1|" + network,
			"VBoxManage|storagectl|" + name + "|--name|SATA|--add|sata|--controller|IntelAhci|--portcount|2",
		}
	}
	disk := folder + "/new vm/new vm.vdi"
	calls := create("new vm", "nat")
	calls[2] += "|--natpf1|tcp2222,tcp,127.0.0.1,2222,,22|--firmware|efi"
	m.expect("create", "new vm", map[string]any{"iso": "a.iso", "diskGB": 8, "ports": []string{"2222:22"}, "args": []string{"--firmware", "efi"}}, append(calls,
		"VBoxManage|createmedium|disk|--filename|"+disk+"|--size|8192|--format|VDI",
		"VBoxManage|storageattach|new vm|--storagectl|SATA|--port|0|--device|0|--type|hdd|--medium|"+disk,
		"VBoxManage|storageattach|new vm|--storagectl|SATA|--port|1|--device|0|--type|dvddrive|--medium|"+m.env.ProjRoot+"/a.iso",
		"VBoxManage|startvm|new vm|--type|headless")...)
	disk = folder + "/broken/broken.vdi"
	_, got, err := m.call("create", "broken", map[string]any{"image": "base.vmdk", "network": "none"})
	broken := append(create("broken", "none"),
		"VBoxManage|clonemedium|disk|"+m.env.ProjRoot+"/base.vmdk|"+disk+"|--format|VDI",
		"VBoxManage|storageattach|broken|--storagectl|SATA|--port|0|--device|0|--type|hdd|--medium|"+disk,
		"VBoxManage|startvm|broken|--type|headless",
		"VBoxManage|controlvm|broken|poweroff",
		"VBoxManage|unregistervm|broken|--delete")
	if err == nil || !strings.Contains(err.Error(), "VT-x") || !slices.Equal(got, broken) {
		t.Fatalf("failed creation: %v\n%s", err, strings.Join(got, "\n"))
	}
	m.expect("start", "slow", nil, "VBoxManage|startvm|slow|--type|headless")
}

func TestVirtualizationVMware(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("uses the Linux folders of VMware")
	}
	m := newMachineEngine(t, "vmware")
	write := func(path, content string) string {
		t.Helper()
		if !filepath.IsAbs(path) {
			path = filepath.Join(m.home, path)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	on := write("elsewhere/on.vmx", `displayName = "Server"`)
	off := write("other/off.vmx", "memsize = \"1\"\n")
	asleep := write("vmware/asleep/asleep.vmx", `displayName = "Asleep"`)
	write("vmware/asleep/asleep.vmss", "")
	twin := write("vmware/twin/twin.vmx", `displayName = "Server"`)
	write(".vmware/inventory.vmls", "vmlist1.config = \""+off+"\"\nvmlist2.config = \""+on+"\"\nvmlist3.config = \"/gone/gone.vmx\"\nvmlist4.config = \"folder1\"\n")
	items := m.expect("list", "", nil, "vmrun|list")["items"].([]virtualization.Item)
	item := func(name, path, state string) virtualization.Item {
		return virtualization.Item{Engine: "vmware", Kind: "vm", ID: path, Name: name, State: state}
	}
	if want := []virtualization.Item{item("Server", on, "running"), item("off", off, "stopped"), item("Asleep", asleep, "suspended"), item("Server", twin, "stopped")}; !slices.Equal(items, want) {
		t.Fatalf("list: %+v", items)
	}
	m.expect("start", "Asleep", nil, "vmrun|list", "vmrun|start|"+asleep+"|nogui")
	m.expect("stop", on, nil, "vmrun|list", "vmrun|stop|"+on+"|soft")
	m.expect("remove", "off", map[string]any{"volumes": true}, "vmrun|list", "vmrun|deleteVM|"+off)
	for name, extra := range map[string]map[string]any{"Server": nil, "missing": nil} {
		if _, _, err := m.call("start", name, extra); err == nil {
			t.Fatalf("started %q", name)
		}
	}
	if _, calls, err := m.call("remove", "off", nil); err == nil || len(calls) != 1 {
		t.Fatalf("disks deleted without volumes: %q", calls)
	}
	path, disk := m.home+"/vmware/new/new.vmx", m.home+"/vmware/new/new.vmdk"
	m.expect("create", "new", map[string]any{"iso": "a.iso", "memoryMB": 4096, "network": "none", "args": []string{"guestOS=debian12-64"}},
		"vmware-vdiskmanager|-c|-s|20GB|-a|lsilogic|-t|0|"+disk, "vmrun|start|"+path+"|nogui")
	config, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`memsize = "4096"`, `guestOS = "debian12-64"`, `ethernet0.present = "FALSE"`, `sata0:0.fileName = "new.vmdk"`, `sata0:1.fileName = "` + m.env.ProjRoot + `/a.iso"`} {
		if strings.Count(string(config), line+"\n") != 1 {
			t.Fatalf("missing %s in\n%s", line, config)
		}
	}
	if strings.Count(string(config), "guestOS") != 1 {
		t.Fatalf("duplicate setting in\n%s", config)
	}
	if _, calls, err := m.call("create", "new", map[string]any{"iso": "a.iso"}); err == nil || len(calls) > 0 {
		t.Fatalf("existing machine replaced: %q", calls)
	}
	path = m.home + "/vmware/copy/copy.vmx"
	m.expect("create", "copy", map[string]any{"image": "base.vmx", "memoryMB": 1024},
		"vmrun|clone|"+m.env.ProjRoot+"/base.vmx|"+path+"|full|-cloneName=copy", "vmrun|start|"+path+"|nogui")
	if config, _ := os.ReadFile(path); string(config) != "displayName = \"old\"\nmemsize = \"1024\"\n" {
		t.Fatalf("copy settings: %q", config)
	}
	for _, extra := range []map[string]any{
		{"image": "disk.qcow2"}, {"iso": "a.iso", "ports": []string{"80:80"}}, {"iso": "a.iso", "network": "vmnet9"},
		{"iso": "a.iso", "args": []string{"--memory"}}, {"iso": "a.iso", "args": []string{"annotation=a\"\nb"}},
	} {
		if _, calls, err := m.call("create", "bad", extra); err == nil || len(calls) > 0 {
			t.Fatalf("accepted %v: %q", extra, calls)
		}
	}
	if _, calls, err := m.call("create", "../bad", map[string]any{"iso": "a.iso"}); err == nil || len(calls) > 0 {
		t.Fatalf("name outside the folder: %q", calls)
	}
}
