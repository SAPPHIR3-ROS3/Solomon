package virtualization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization/qemu"
)

type qemuEngine struct{}

func (q qemuEngine) Name() string { return "qemu" }

func (q qemuEngine) Kind() string { return KindVM }

func (q qemuEngine) Version(ctx context.Context) (string, error) {
	if err := qemu.Supported(); err != nil {
		return "", err
	}
	result, err := succeed(ctx, "", qemu.System, "--version")
	version, _, _ := strings.Cut(result.Output, "\n")
	if qemu.Accelerated() {
		return version + ", KVM acceleration", err
	}
	return version + ", no access to /dev/kvm: slow software emulation", err
}

func (q qemuEngine) Plan(ctx context.Context, r Request) (Plan, error) {
	if err := qemu.Supported(); err != nil {
		return Plan{}, err
	}
	switch r.Action {
	case "list":
		return machineList(r, "qemu list", q.list)
	case "create":
		return q.create(r)
	case "register":
		return q.register(r)
	case "stats", "exec", "pull":
		return Plan{}, unsupported(q, r.Action, "forward guest port 22 and connect over SSH, or send monitor commands with action cli")
	}
	if r.Name == "" {
		return Plan{}, fmt.Errorf("name is required")
	}
	vm, err := qemu.Find(r.Name)
	if err != nil {
		return Plan{}, err
	}
	network := r.Name
	if vm.Created() && vm.Machine.Offline && len(vm.Machine.Args) == 0 {
		network = ""
	}
	switch r.Action {
	case "inspect":
		return Plan{Command: "qemu inspect " + r.Name, Run: func(ctx context.Context) (Result, error) {
			details := map[string]any{"state": vm.State(ctx)}
			if vm.Dir != "" {
				details["machine"], details["directory"] = vm.Machine, vm.Dir
			}
			if vm.Process != nil {
				details["pid"], details["command"] = vm.Process.PID, vm.Process.Args
			}
			data, err := json.MarshalIndent(details, "", "  ")
			return Result{Output: string(data)}, err
		}}, nil
	case "logs":
		path := ""
		if vm.Created() {
			path = qemu.Serial(vm.Dir)
		} else if vm.Process != nil {
			path = vm.Process.Serial()
		}
		if path == "" {
			return Plan{}, fmt.Errorf("%s is not running or does not write its serial console to a file", r.Name)
		}
		return Plan{Command: "tail " + Quote([]string{path}), Run: func(context.Context) (Result, error) {
			return tailFile(path, or(r.Tail, 200))
		}}, nil
	case "start":
		return q.start(vm, network)
	case "stop":
		return q.onVM(vm, "system_powerdown", "", func(ctx context.Context, vm qemu.VM) (Result, error) {
			if vm.State(ctx) == "paused" {
				return Result{}, fmt.Errorf("%s is paused and cannot shut down; resume it first, or use action kill to power it off", r.Name)
			}
			return Result{}, late(vm.PowerOff(ctx), "the guest ignored the power button or did not shut down in time; shut it down from inside, or use action kill to power it off")
		}), nil
	case "kill":
		return q.kill(vm), nil
	case "restart":
		return q.monitor(vm, network, "system_reset"), nil
	case "pause":
		return q.monitor(vm, "", "stop"), nil
	case "resume":
		return q.monitor(vm, network, "cont"), nil
	case "remove":
		return q.remove(vm, r.Force)
	case "snapshots", "snapshot", "restore", "deleteSnapshot":
		if strings.ContainsAny(r.Snapshot, " \t\"'\\") {
			return Plan{}, fmt.Errorf("invalid snapshot %q; use a name without spaces or quotes", r.Snapshot)
		}
		return q.snapshot(vm, r, network), nil
	case "cli":
		return q.monitor(vm, r.Name, strings.Join(r.Args, " ")), nil
	default:
		return Plan{}, unsupported(q, r.Action, "use action cli")
	}
}

func (q qemuEngine) list(ctx context.Context) (Result, error) {
	vms, err := qemu.List()
	items := make([]Item, len(vms))
	var group sync.WaitGroup
	for i, vm := range vms {
		group.Go(func() {
			item := Item{Engine: q.Name(), Kind: q.Kind(), Name: vm.Name, State: vm.State(ctx)}
			switch {
			case vm.Created():
				machine := vm.Machine
				item.Image, item.Ports = machine.Image, strings.Join(machine.Forwards, ", ")
				item.Memory, item.CPU = strconv.Itoa(machine.MemoryMB)+" MB", strconv.Itoa(machine.CPUs)
			case vm.Registered():
				item.Detail = "registered, started with " + Quote(vm.Machine.Launch)
			default:
				item.Detail = fmt.Sprintf("started outside Solomon, process %d", vm.Process.PID)
			}
			items[i] = item
		})
	}
	group.Wait()
	return Result{Items: items}, err
}

func (q qemuEngine) register(r Request) (Plan, error) {
	if r.Image != "" || r.ISO != "" || r.Network != "" || len(r.Args)+len(r.Ports)+len(r.Mounts)+len(r.Env) > 0 {
		return Plan{}, fmt.Errorf("register takes only name and command")
	}
	dir, err := qemu.Dir(r.Name)
	if err != nil {
		return Plan{}, err
	}
	if !filepath.IsAbs(r.Command[0]) {
		return Plan{}, fmt.Errorf("command must start with the absolute path of the program or script that starts the virtual machine")
	}
	if _, err := exec.LookPath(r.Command[0]); err != nil {
		return Plan{}, err
	}
	machine := qemu.Machine{Name: r.Name, Launch: r.Command}
	return Plan{Command: "qemu register " + r.Name + ": " + Quote(r.Command), Run: func(context.Context) (Result, error) {
		return Result{Output: r.Name + " is registered"}, machine.Save(dir)
	}}, nil
}

func (q qemuEngine) start(vm qemu.VM, network string) (Plan, error) {
	if vm.Dir == "" {
		return Plan{}, fmt.Errorf("%s is already running", vm.Name)
	}
	words, dir := vm.Machine.Launch, ""
	if vm.Registered() {
		dir = filepath.Dir(words[0])
	} else {
		words = vm.Machine.StartCommand(vm.Dir)
	}
	return Plan{Command: Quote(words), Network: network, Run: func(ctx context.Context) (Result, error) {
		current, err := vm.Refresh()
		if err != nil {
			return Result{}, err
		}
		if state := current.State(ctx); state != "stopped" {
			return Result{}, fmt.Errorf("%s is already %s", vm.Name, state)
		}
		result, err := succeed(ctx, dir, words...)
		if !vm.Registered() {
			return result, err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return result, fmt.Errorf("the command did not return; it must leave the virtual machine in the background, for example with -daemonize: %w", err)
		}
		if err != nil {
			return result, err
		}
		if current, err = vm.Refresh(); err == nil && current.Process == nil {
			err = fmt.Errorf("the command ended, but no running virtual machine is named %s; register it with the value of its -name option", vm.Name)
		}
		return result, err
	}}, nil
}

func (q qemuEngine) remove(vm qemu.VM, force bool) (Plan, error) {
	if vm.Dir == "" {
		return Plan{}, fmt.Errorf("%s was started outside Solomon, which does not know its files; use action kill to power it off", vm.Name)
	}
	if vm.Registered() {
		return Plan{Command: "qemu unregister " + vm.Name, Run: func(context.Context) (Result, error) {
			return Result{Output: vm.Name + " is no longer registered; its files were not touched"}, os.RemoveAll(vm.Dir)
		}}, nil
	}
	return Plan{Command: "rm -r " + Quote([]string{vm.Dir}), Run: func(ctx context.Context) (Result, error) {
		current, err := vm.Refresh()
		if err != nil {
			return Result{}, err
		}
		if state := current.State(ctx); state != "stopped" {
			if !force {
				return Result{}, fmt.Errorf("%s is %s; stop it first or set force", vm.Name, state)
			}
			if result, err := q.kill(vm).Run(ctx); err != nil {
				return result, err
			}
		}
		return Result{}, os.RemoveAll(vm.Dir)
	}}, nil
}

func (q qemuEngine) create(r Request) (Plan, error) {
	if err := vmOptions(r); err != nil {
		return Plan{}, err
	}
	if r.Network != "" && r.Network != "none" && r.Network != "user" {
		return Plan{}, fmt.Errorf("the qemu engine supports only the networks user and none")
	}
	machine := qemu.Machine{
		Name: r.Name, Image: r.Image, ISO: r.ISO, DiskGB: r.DiskGB, MemoryMB: or(r.MemoryMB, 2048), CPUs: or(r.CPUs, 2),
		Offline: r.Network == "none", Args: r.Args,
	}
	if machine.Image == "" {
		machine.DiskGB = or(machine.DiskGB, 20)
	}
	if machine.Offline && len(r.Ports) > 0 {
		return Plan{}, fmt.Errorf("ports need a network")
	}
	ports, err := forwardedPorts(r.Ports)
	if err != nil {
		return Plan{}, err
	}
	for _, port := range ports {
		machine.Forwards = append(machine.Forwards, fmt.Sprintf("%s:%s:%d-:%d", port.Protocol, port.Address, port.Host, port.Guest))
	}
	dir, err := qemu.Dir(r.Name)
	if err != nil {
		return Plan{}, err
	}
	disk, err := machine.DiskCommand(dir)
	if err != nil {
		return Plan{}, err
	}
	start := machine.StartCommand(dir)
	network := r.Name
	if machine.Offline && len(r.Args) == 0 {
		network = ""
	}
	return Plan{Command: Quote(disk) + "\n" + Quote(start), Network: network, Run: func(ctx context.Context) (Result, error) {
		if err := machine.Save(dir); err != nil {
			return Result{}, err
		}
		for _, words := range [][]string{disk, start} {
			if result, err := succeed(ctx, "", words...); err != nil {
				return result, errors.Join(err, os.RemoveAll(dir))
			}
		}
		return Result{Output: r.Name + " is running"}, nil
	}}, nil
}

func late(err error, message string) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New(message)
	}
	return err
}

func (q qemuEngine) onVM(vm qemu.VM, line, network string, run func(context.Context, qemu.VM) (Result, error)) Plan {
	return Plan{Command: "qemu monitor " + vm.Name + ": " + line, Network: network, Run: func(ctx context.Context) (Result, error) {
		current, err := vm.Refresh()
		if err != nil {
			return Result{}, err
		}
		return run(ctx, current)
	}}
}

func (q qemuEngine) kill(vm qemu.VM) Plan {
	plan := q.onVM(vm, "", "", func(ctx context.Context, vm qemu.VM) (Result, error) {
		return Result{}, late(vm.Kill(ctx), "the virtual machine did not exit")
	})
	plan.Command = "qemu kill " + vm.Name
	if vm.Process != nil {
		plan.Command += fmt.Sprintf(" (process %d)", vm.Process.PID)
	}
	return plan
}

func (q qemuEngine) monitor(vm qemu.VM, network, line string) Plan {
	return q.onVM(vm, line, network, func(ctx context.Context, vm qemu.VM) (result Result, err error) {
		err = vm.WithMonitor(ctx, func(monitor *qemu.Monitor) error {
			result.Output, err = monitor.Human(line)
			return err
		})
		return result, err
	})
}

func (q qemuEngine) snapshot(vm qemu.VM, r Request, network string) Plan {
	line := map[string]string{"snapshots": "query-block", "snapshot": "snapshot-save", "restore": "snapshot-load", "deleteSnapshot": "snapshot-delete"}[r.Action]
	offline := []string{qemu.Image, "snapshot", map[string]string{"snapshots": "-l", "snapshot": "-c", "restore": "-a", "deleteSnapshot": "-d"}[r.Action]}
	if r.Action != "snapshots" {
		line += " " + r.Snapshot
		offline = append(offline, r.Snapshot)
	}
	offline = append(offline, qemu.Disk(vm.Dir))
	if r.Action != "restore" {
		network = ""
	}
	return q.onVM(vm, line, network, func(ctx context.Context, vm qemu.VM) (result Result, err error) {
		err = vm.WithMonitor(ctx, func(monitor *qemu.Monitor) error {
			switch r.Action {
			case "snapshot":
				return monitor.SaveSnapshot(r.Snapshot)
			case "restore":
				return monitor.RestoreSnapshot(r.Snapshot)
			case "deleteSnapshot":
				return monitor.DeleteSnapshot(r.Snapshot)
			}
			result.Output, err = monitor.Snapshots()
			return err
		})
		if errors.Is(err, qemu.ErrStopped) && vm.Created() {
			return succeed(ctx, "", offline...)
		}
		return result, err
	})
}

func tailFile(path string, tail int) (Result, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, err
	}
	defer file.Close()
	output := &tailBuffer{}
	if _, err := io.Copy(output, file); err != nil {
		return Result{}, err
	}
	output.trim()
	return Result{Output: tailLines(strings.ToValidUTF8(string(output.data), "\uFFFD"), tail), Truncated: output.truncated}, nil
}
