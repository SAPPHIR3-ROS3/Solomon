package virtualization

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type virtualBox struct {
	dir string
}

var virtualBoxMachine = regexp.MustCompile(`(?m)^"(.*)" \{([0-9a-fA-F-]+)\}\s*$`)

func (v virtualBox) Name() string { return "virtualbox" }

func (v virtualBox) Kind() string { return KindVM }

func (v virtualBox) binary() string {
	return locate("VBoxManage", os.Getenv("VBOX_MSI_INSTALL_PATH"), filepath.Join(os.Getenv("ProgramFiles"), "Oracle", "VirtualBox"), "/usr/local/bin")
}

func (v virtualBox) manage(ctx context.Context, words ...string) (Result, error) {
	return succeed(ctx, v.dir, append([]string{v.binary()}, words...)...)
}

func (v virtualBox) Version(ctx context.Context) (string, error) {
	result, err := v.manage(ctx, "--version")
	return lastLine(result.Output), err
}

func (v virtualBox) Plan(ctx context.Context, r Request) (Plan, error) {
	manage := func(network string, words ...string) (Plan, error) {
		return commandPlan(v.dir, network, r.Action != "cli", append([]string{v.binary()}, words...)...), nil
	}
	switch r.Action {
	case "list":
		return machineList(r, "VBoxManage list vms", v.list)
	case "create":
		return v.create(ctx, r)
	case "inspect":
		return manage("", "showvminfo", r.Name, "--machinereadable")
	case "logs":
		plan, err := manage("", "showvminfo", r.Name, "--log", "0")
		run := plan.Run
		plan.Run = func(ctx context.Context) (Result, error) {
			result, err := run(ctx)
			result.Output = tailLines(result.Output, or(r.Tail, 200))
			return result, err
		}
		return plan, err
	case "start":
		return manage(r.Name, "startvm", r.Name, "--type", "headless")
	case "stop":
		return manage("", "controlvm", r.Name, "acpipowerbutton")
	case "restart":
		return manage(r.Name, "controlvm", r.Name, "reset")
	case "pause":
		return manage("", "controlvm", r.Name, "pause")
	case "resume":
		return manage(r.Name, "controlvm", r.Name, "resume")
	case "kill":
		return manage("", "controlvm", r.Name, "poweroff")
	case "remove":
		if r.Force {
			return Plan{}, unsupported(v, "forced removal", "use action kill before remove")
		}
		if r.Volumes {
			return manage("", "unregistervm", r.Name, "--delete")
		}
		return manage("", "unregistervm", r.Name)
	case "snapshots":
		words := []string{v.binary(), "snapshot", r.Name, "list"}
		return Plan{Command: Quote(words), Run: func(ctx context.Context) (Result, error) {
			result, err := execute(ctx, v.dir, words...)
			if err == nil && result.Exit != 0 && !strings.Contains(result.Output, "does not have any snapshots") {
				err = fmt.Errorf("VBoxManage exited with %d: %s", result.Exit, lastLines(result.Output))
			}
			result.Exit = 0
			return result, err
		}}, nil
	case "snapshot":
		return manage("", "snapshot", r.Name, "take", r.Snapshot)
	case "restore":
		return manage("", "snapshot", r.Name, "restore", r.Snapshot)
	case "deleteSnapshot":
		return manage("", "snapshot", r.Name, "delete", r.Snapshot)
	case "cli":
		return manage(r.Args[0], r.Args...)
	default:
		return Plan{}, unsupported(v, r.Action, "forward guest port 22 and connect over SSH, or use action cli")
	}
}

func (v virtualBox) list(ctx context.Context) (Result, error) {
	names, err := v.manage(ctx, "list", "vms")
	if err != nil {
		return names, err
	}
	items := []Item{}
	for _, match := range virtualBoxMachine.FindAllStringSubmatch(names.Output, -1) {
		info, err := v.manage(ctx, "showvminfo", match[2], "--machinereadable")
		if err != nil {
			return Result{}, err
		}
		item := Item{Engine: v.Name(), Kind: v.Kind(), Name: match[1], ID: match[2]}
		for line := range strings.Lines(info.Output) {
			key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch value = strings.Trim(value, `"`); key {
			case "VMState":
				item.State = value
			case "memory":
				item.Memory = value + " MB"
			case "cpus":
				item.CPU = value
			}
		}
		items = append(items, item)
	}
	return Result{Items: items}, nil
}

func (v virtualBox) folder(ctx context.Context) (string, error) {
	result, err := v.manage(ctx, "list", "systemproperties")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(result.Output) {
		if value, ok := strings.CutPrefix(line, "Default machine folder:"); ok {
			return strings.TrimSpace(value), nil
		}
	}
	return "", fmt.Errorf("VBoxManage did not report the default machine folder")
}

func (v virtualBox) create(ctx context.Context, r Request) (Plan, error) {
	if err := newMachine(r); err != nil {
		return Plan{}, err
	}
	network := or(r.Network, "nat")
	if network != "nat" && network != "none" {
		return Plan{}, fmt.Errorf("create supports the networks nat and none; add others with action cli")
	}
	if network == "none" && len(r.Ports) > 0 {
		return Plan{}, fmt.Errorf("ports need a network")
	}
	ports, err := forwardedPorts(r.Ports)
	if err != nil {
		return Plan{}, err
	}
	folder, err := v.folder(ctx)
	if err != nil {
		return Plan{}, err
	}
	modify := []string{
		"modifyvm", r.Name, "--memory", strconv.Itoa(or(r.MemoryMB, 2048)), "--cpus", strconv.Itoa(or(r.CPUs, 2)),
		"--ioapic", "on", "--boot1", "disk", "--boot2", "dvd", "--boot3", "none", "--boot4", "none", "--nic1", network,
	}
	for _, port := range ports {
		modify = append(modify, "--natpf1", fmt.Sprintf("%s%d,%s,%s,%d,,%d", port.Protocol, port.Host, port.Protocol, port.Address, port.Host, port.Guest))
	}
	disk := filepath.Join(folder, r.Name, r.Name+".vdi")
	steps := [][]string{
		{"createvm", "--name", r.Name, "--basefolder", folder, "--ostype", "Other_64", "--register"},
		append(modify, r.Args...),
		{"storagectl", r.Name, "--name", "SATA", "--add", "sata", "--controller", "IntelAhci", "--portcount", "2"},
	}
	if r.Image != "" {
		steps = append(steps, []string{"clonemedium", "disk", r.Image, disk, "--format", "VDI"})
		if r.DiskGB > 0 {
			steps = append(steps, []string{"modifymedium", "disk", disk, "--resize", strconv.Itoa(r.DiskGB * 1024)})
		}
	} else {
		steps = append(steps, []string{"createmedium", "disk", "--filename", disk, "--size", strconv.Itoa(or(r.DiskGB, 20) * 1024), "--format", "VDI"})
	}
	steps = append(steps, []string{"storageattach", r.Name, "--storagectl", "SATA", "--port", "0", "--device", "0", "--type", "hdd", "--medium", disk})
	if r.ISO != "" {
		steps = append(steps, []string{"storageattach", r.Name, "--storagectl", "SATA", "--port", "1", "--device", "0", "--type", "dvddrive", "--medium", r.ISO})
	}
	steps = append(steps, []string{"startvm", r.Name, "--type", "headless"})
	commands := make([]string, len(steps))
	for i, step := range steps {
		commands[i] = Quote(append([]string{v.binary()}, step...))
	}
	target := r.Name
	if network == "none" && len(r.Args) == 0 {
		target = ""
	}
	return Plan{Command: strings.Join(commands, "\n"), Network: target, Run: func(ctx context.Context) (Result, error) {
		for i, step := range steps {
			result, err := v.manage(ctx, step...)
			if err != nil && i > 0 {
				err = undo(ctx, err, func(ctx context.Context) error {
					_, _ = v.manage(ctx, "controlvm", r.Name, "poweroff")
					_, err := v.manage(ctx, "unregistervm", r.Name, "--delete")
					return err
				})
			}
			if err != nil {
				return result, err
			}
		}
		return Result{Output: r.Name + " is running"}, nil
	}}, nil
}
