package virtualization

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type libvirt struct {
	dir string
}

func (l libvirt) Name() string { return "libvirt" }

func (l libvirt) Kind() string { return KindVM }

func (l libvirt) Version(ctx context.Context) (string, error) {
	version, err := succeed(ctx, l.dir, "virsh", "version", "--daemon")
	if err != nil {
		return "", err
	}
	uri, err := succeed(ctx, l.dir, "virsh", "uri")
	return strings.TrimSpace(uri.Output) + " " + lastLine(version.Output), err
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return lines[len(lines)-1]
}

func (l libvirt) Plan(_ context.Context, r Request) (Plan, error) {
	virsh := func(network string, words ...string) (Plan, error) {
		return commandPlan(l.dir, network, r.Action != "cli", append([]string{"virsh"}, words...)...), nil
	}
	switch r.Action {
	case "list":
		return machineList(r, "virsh list --all", l.list)
	case "stats":
		words := []string{"domstats"}
		if r.Name != "" {
			words = append(words, r.Name)
		}
		return virsh("", words...)
	case "inspect":
		return virsh("", "dumpxml", r.Name)
	case "create":
		words, err := l.install(r)
		if err != nil {
			return Plan{}, err
		}
		network := r.Name
		if r.Network == "none" && len(r.Args) == 0 {
			network = ""
		}
		return commandPlan(l.dir, network, true, words...), nil
	case "start", "resume":
		return virsh(r.Name, r.Action, r.Name)
	case "restart":
		return virsh(r.Name, "reboot", r.Name)
	case "stop":
		return virsh("", "shutdown", r.Name)
	case "pause":
		return virsh("", "suspend", r.Name)
	case "kill":
		return virsh("", "destroy", r.Name)
	case "remove":
		if r.Force {
			return Plan{}, unsupported(l, "forced removal", "use action kill before remove")
		}
		words := []string{"undefine", r.Name, "--managed-save", "--snapshots-metadata", "--nvram"}
		if r.Volumes {
			words = append(words, "--remove-all-storage")
		}
		return virsh("", words...)
	case "snapshots":
		return virsh("", "snapshot-list", r.Name)
	case "snapshot":
		return virsh("", "snapshot-create-as", r.Name, r.Snapshot)
	case "restore":
		return virsh(r.Name, "snapshot-revert", r.Name, r.Snapshot)
	case "deleteSnapshot":
		return virsh("", "snapshot-delete", r.Name, r.Snapshot)
	case "cli":
		return virsh(r.Args[0], r.Args...)
	default:
		return Plan{}, unsupported(l, r.Action, "connect to the guest over SSH or use action cli")
	}
}

func (l libvirt) list(ctx context.Context) (Result, error) {
	names, err := succeed(ctx, l.dir, "virsh", "list", "--all", "--name")
	if err != nil {
		return names, err
	}
	items := []Item{}
	for line := range strings.Lines(names.Output) {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		state, err := succeed(ctx, l.dir, "virsh", "domstate", name)
		if err != nil {
			return Result{}, err
		}
		items = append(items, Item{Engine: l.Name(), Kind: l.Kind(), Name: name, State: strings.TrimSpace(state.Output)})
	}
	return Result{Items: items}, nil
}

func (l libvirt) install(r Request) ([]string, error) {
	if err := vmOptions(r); err != nil {
		return nil, err
	}
	if len(r.Ports) > 0 {
		return nil, fmt.Errorf("libvirt does not forward ports; reach the guest through its network address")
	}
	words := []string{"virt-install", "--noautoconsole", "--name", r.Name, "--memory", strconv.Itoa(or(r.MemoryMB, 2048)), "--vcpus", strconv.Itoa(or(r.CPUs, 2)), "--osinfo", "detect=on,require=off"}
	switch {
	case r.Image != "":
		words = append(words, "--disk", "path="+r.Image)
	default:
		words = append(words, "--disk", "size="+strconv.Itoa(or(r.DiskGB, 20)))
	}
	if r.ISO != "" {
		words = append(words, "--cdrom", r.ISO)
	} else {
		words = append(words, "--import")
	}
	if r.Network != "" {
		network := r.Network
		if network != "none" && network != "user" && !strings.Contains(network, "=") {
			network = "network=" + network
		}
		words = append(words, "--network", network)
	}
	return append(words, r.Args...), nil
}

func vmOptions(r Request) error {
	if len(r.Mounts) > 0 || len(r.Env) > 0 || len(r.Command) > 0 {
		return fmt.Errorf("mounts, env and command apply only to containers")
	}
	if r.Image == "" && r.ISO == "" {
		return fmt.Errorf("image (a disk image) or iso (an installer) is required")
	}
	if strings.Contains(r.Image+r.ISO, ",") {
		return fmt.Errorf("image and iso paths must not contain commas")
	}
	return nil
}

func or[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}
