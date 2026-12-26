package virtualization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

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
	case "stats", "exec", "pull":
		return Plan{}, unsupported(q, r.Action, "forward guest port 22 and connect over SSH, or send monitor commands with action cli")
	}
	if r.Name == "" {
		return Plan{}, fmt.Errorf("name is required")
	}
	machine, dir, err := qemu.Load(r.Name)
	if err != nil {
		return Plan{}, err
	}
	network := r.Name
	if machine.Offline && len(machine.Args) == 0 {
		network = ""
	}
	switch r.Action {
	case "inspect":
		return Plan{Command: "qemu inspect " + r.Name, Run: func(ctx context.Context) (Result, error) {
			data, err := json.MarshalIndent(map[string]any{"machine": machine, "directory": dir, "state": qemu.State(ctx, r.Name)}, "", "  ")
			return Result{Output: string(data)}, err
		}}, nil
	case "logs":
		return Plan{Command: "tail " + Quote([]string{qemu.Serial(dir)}), Run: func(context.Context) (Result, error) {
			return tailFile(qemu.Serial(dir), or(r.Tail, 200))
		}}, nil
	case "start":
		words := machine.StartCommand(dir)
		return Plan{Command: Quote(words), Network: network, Run: func(ctx context.Context) (Result, error) {
			if state := qemu.State(ctx, r.Name); state != "stopped" {
				return Result{}, fmt.Errorf("%s is already %s", r.Name, state)
			}
			return succeed(ctx, "", words...)
		}}, nil
	case "stop":
		plan := q.shutdown(r.Name, "system_powerdown", "the guest ignored the power button or did not shut down in time; shut it down from inside, or use action kill to power it off")
		run := plan.Run
		plan.Run = func(ctx context.Context) (Result, error) {
			if qemu.State(ctx, r.Name) == "paused" {
				return Result{}, fmt.Errorf("%s is paused and cannot shut down; resume it first, or use action kill to power it off", r.Name)
			}
			return run(ctx)
		}
		return plan, nil
	case "kill":
		return q.shutdown(r.Name, "quit", "the virtual machine did not exit"), nil
	case "restart":
		return q.monitor(r.Name, network, "system_reset"), nil
	case "pause":
		return q.monitor(r.Name, "", "stop"), nil
	case "resume":
		return q.monitor(r.Name, network, "cont"), nil
	case "remove":
		return Plan{Command: "rm -r " + Quote([]string{dir}), Run: func(ctx context.Context) (Result, error) {
			if state := qemu.State(ctx, r.Name); state != "stopped" {
				if !r.Force {
					return Result{}, fmt.Errorf("%s is %s; stop it first or set force", r.Name, state)
				}
				if result, err := q.shutdown(r.Name, "quit", "the virtual machine did not exit").Run(ctx); err != nil {
					return result, err
				}
			}
			return Result{}, os.RemoveAll(dir)
		}}, nil
	case "snapshots", "snapshot", "restore", "deleteSnapshot":
		if strings.ContainsAny(r.Snapshot, " \t\"'\\") {
			return Plan{}, fmt.Errorf("invalid snapshot %q; use a name without spaces or quotes", r.Snapshot)
		}
		return q.snapshot(r, dir, network), nil
	case "cli":
		return q.monitor(r.Name, r.Name, strings.Join(r.Args, " ")), nil
	default:
		return Plan{}, unsupported(q, r.Action, "use action cli")
	}
}

func (q qemuEngine) list(ctx context.Context) (Result, error) {
	machines, err := qemu.List()
	items := []Item{}
	for _, machine := range machines {
		items = append(items, Item{
			Engine: q.Name(), Kind: q.Kind(), Name: machine.Name, State: qemu.State(ctx, machine.Name), Image: machine.Image,
			Ports: strings.Join(machine.Forwards, ", "), Memory: strconv.Itoa(machine.MemoryMB) + " MB", CPU: strconv.Itoa(machine.CPUs),
		})
	}
	return Result{Items: items}, err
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

func (q qemuEngine) shutdown(name, command, late string) Plan {
	return Plan{Command: "qemu monitor " + name + ": " + command, Run: func(ctx context.Context) (Result, error) {
		monitor, err := qemu.Dial(ctx, name)
		if err != nil {
			return Result{}, err
		}
		defer monitor.Close()
		err = monitor.Shutdown(command)
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New(late)
		}
		return Result{}, err
	}}
}

func (q qemuEngine) monitor(name, network, line string) Plan {
	return Plan{Command: "qemu monitor " + name + ": " + line, Network: network, Run: func(ctx context.Context) (Result, error) {
		monitor, err := qemu.Dial(ctx, name)
		if err != nil {
			return Result{}, err
		}
		defer monitor.Close()
		output, err := monitor.Human(line)
		return Result{Output: output}, err
	}}
}

func (q qemuEngine) snapshot(r Request, dir, network string) Plan {
	line := map[string]string{"snapshots": "info snapshots", "snapshot": "savevm " + r.Snapshot, "restore": "loadvm " + r.Snapshot, "deleteSnapshot": "delvm " + r.Snapshot}[r.Action]
	offline := []string{qemu.Image, "snapshot", map[string]string{"snapshots": "-l", "snapshot": "-c", "restore": "-a", "deleteSnapshot": "-d"}[r.Action]}
	if r.Action != "snapshots" {
		offline = append(offline, r.Snapshot)
	}
	offline = append(offline, qemu.Disk(dir))
	live := q.monitor(r.Name, network, line)
	if r.Action != "restore" {
		network = ""
	}
	return Plan{Command: live.Command, Network: network, Run: func(ctx context.Context) (Result, error) {
		result, err := live.Run(ctx)
		if errors.Is(err, qemu.ErrStopped) {
			return succeed(ctx, "", offline...)
		}
		if err == nil && r.Action != "snapshots" && strings.TrimSpace(result.Output) != "" {
			err = errors.New(strings.TrimSpace(result.Output))
		}
		return result, err
	}}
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
