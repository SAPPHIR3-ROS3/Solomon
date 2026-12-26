package virtualization

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type vmware struct {
	dir string
}

type vmwareMachine struct {
	name  string
	path  string
	state string
}

var (
	vmrunVersion  = regexp.MustCompile(`(?i)vmrun version [^\r\n]+`)
	vmwareLibrary = regexp.MustCompile(`(?m)"([^"\r\n]+\.vmx)"`)
)

func (w vmware) Name() string { return "vmware" }

func (w vmware) Kind() string { return KindVM }

func (w vmware) binary(name string) string {
	return locate(name,
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "VMware", "VMware Workstation"),
		filepath.Join(os.Getenv("ProgramFiles"), "VMware", "VMware Workstation"),
		"/Applications/VMware Fusion.app/Contents/Library")
}

func (w vmware) vmrun(ctx context.Context, words ...string) (Result, error) {
	return succeed(ctx, w.dir, append([]string{w.binary("vmrun")}, words...)...)
}

func (w vmware) Version(ctx context.Context) (string, error) {
	result, err := execute(ctx, w.dir, w.binary("vmrun"))
	if err != nil {
		return "", err
	}
	if version := vmrunVersion.FindString(result.Output); version != "" {
		return version, nil
	}
	return "vmrun", nil
}

func (w vmware) Plan(ctx context.Context, r Request) (Plan, error) {
	vmrun := func(network string, words ...string) (Plan, error) {
		return commandPlan(w.dir, network, r.Action != "cli", append([]string{w.binary("vmrun")}, words...)...), nil
	}
	switch r.Action {
	case "list":
		return machineList(r, "vmrun list", w.list)
	case "create":
		return w.create(r)
	case "cli":
		return vmrun(r.Args[0], r.Args...)
	case "stats", "exec", "pull":
		return Plan{}, unsupported(w, r.Action, "connect to the guest over SSH or use action cli")
	}
	machine, err := w.find(ctx, r.Name)
	if err != nil {
		return Plan{}, err
	}
	path := machine.path
	switch r.Action {
	case "inspect":
		return Plan{Command: "read " + Quote([]string{path}), Run: func(context.Context) (Result, error) {
			data, err := os.ReadFile(path)
			return Result{Output: strings.ToValidUTF8(string(data), "\uFFFD")}, err
		}}, nil
	case "logs":
		log := filepath.Join(filepath.Dir(path), "vmware.log")
		return Plan{Command: "tail " + Quote([]string{log}), Run: func(context.Context) (Result, error) {
			return tailFile(log, or(r.Tail, 200))
		}}, nil
	case "start":
		return vmrun(machine.name, "start", path, "nogui")
	case "stop":
		return vmrun("", "stop", path, "soft")
	case "kill":
		return vmrun("", "stop", path, "hard")
	case "restart":
		return vmrun(machine.name, "reset", path, "soft")
	case "pause":
		return vmrun("", "pause", path)
	case "resume":
		return vmrun(machine.name, "unpause", path)
	case "remove":
		if r.Force {
			return Plan{}, unsupported(w, "forced removal", "use action kill before remove")
		}
		if !r.Volumes {
			return Plan{}, fmt.Errorf("removing a VMware machine always deletes its disks; set volumes to confirm")
		}
		return vmrun("", "deleteVM", path)
	case "snapshots":
		return vmrun("", "listSnapshots", path)
	case "snapshot":
		return vmrun("", "snapshot", path, r.Snapshot)
	case "restore":
		return vmrun("", "revertToSnapshot", path, r.Snapshot)
	case "deleteSnapshot":
		return vmrun("", "deleteSnapshot", path, r.Snapshot)
	default:
		return Plan{}, unsupported(w, r.Action, "use action cli")
	}
}

func vmwareFolders() (machines, library string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Virtual Machines.localized"), filepath.Join(home, "Library", "Application Support", "VMware Fusion", "vmInventory"), nil
	case "windows":
		return filepath.Join(home, "Documents", "Virtual Machines"), filepath.Join(os.Getenv("APPDATA"), "VMware", "inventory.vmls"), nil
	}
	return filepath.Join(home, "vmware"), filepath.Join(home, ".vmware", "inventory.vmls"), nil
}

func (w vmware) machines(ctx context.Context) ([]vmwareMachine, error) {
	running, err := w.vmrun(ctx, "list")
	if err != nil {
		return nil, err
	}
	folder, library, err := vmwareFolders()
	if err != nil {
		return nil, err
	}
	var machines []vmwareMachine
	var files []os.FileInfo
	add := func(path, state string) {
		path = strings.TrimSpace(path)
		info, err := os.Stat(path)
		if err != nil || !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".vmx") {
			return
		}
		for _, known := range files {
			if os.SameFile(known, info) {
				return
			}
		}
		files = append(files, info)
		if state == "" {
			state = "stopped"
			if saved, _ := filepath.Glob(filepath.Join(globEscape(filepath.Dir(path)), "*.vmss")); len(saved) > 0 {
				state = "suspended"
			}
		}
		name := vmxValue(path, "displayName")
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		machines = append(machines, vmwareMachine{name: name, path: path, state: state})
	}
	for line := range strings.Lines(running.Output) {
		add(line, "running")
	}
	data, err := os.ReadFile(library)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, match := range vmwareLibrary.FindAllStringSubmatch(string(data), -1) {
		add(match[1], "")
	}
	found, err := filepath.Glob(filepath.Join(globEscape(folder), "*", "*.vmx"))
	if err != nil {
		return nil, err
	}
	for _, path := range found {
		add(path, "")
	}
	return machines, nil
}

func globEscape(path string) string {
	if runtime.GOOS == "windows" {
		return path
	}
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(path)
}

func (w vmware) list(ctx context.Context) (Result, error) {
	machines, err := w.machines(ctx)
	items := []Item{}
	for _, machine := range machines {
		items = append(items, Item{Engine: w.Name(), Kind: w.Kind(), ID: machine.path, Name: machine.name, State: machine.state})
	}
	return Result{Items: items}, err
}

func (w vmware) find(ctx context.Context, name string) (vmwareMachine, error) {
	machines, err := w.machines(ctx)
	if err != nil {
		return vmwareMachine{}, err
	}
	var found []vmwareMachine
	for _, machine := range machines {
		if machine.path == name {
			return machine, nil
		}
		if machine.name == name {
			found = append(found, machine)
		}
	}
	switch len(found) {
	case 0:
		return vmwareMachine{}, fmt.Errorf("no VMware machine named %q", name)
	case 1:
		return found[0], nil
	}
	return vmwareMachine{}, fmt.Errorf("%d VMware machines are named %q; use the path in the ID of the list as name", len(found), name)
}

func (w vmware) create(r Request) (Plan, error) {
	if err := newMachine(r); err != nil {
		return Plan{}, err
	}
	if len(r.Ports) > 0 {
		return Plan{}, fmt.Errorf("vmware does not forward ports; reach the guest through the address given by action cli with getGuestIPAddress")
	}
	settings, err := vmxArguments(r.Args)
	if err != nil {
		return Plan{}, err
	}
	folder, _, err := vmwareFolders()
	if err != nil {
		return Plan{}, err
	}
	dir := filepath.Join(folder, r.Name)
	path, disk := filepath.Join(dir, r.Name+".vmx"), filepath.Join(dir, r.Name+".vmdk")
	clone := strings.EqualFold(filepath.Ext(r.Image), ".vmx")
	target := r.Name
	var steps [][]string
	switch {
	case clone:
		if r.ISO != "" || r.DiskGB > 0 || r.Network != "" {
			return Plan{}, fmt.Errorf("a copy of a .vmx machine keeps its devices; change them with args")
		}
		steps = append(steps, []string{w.binary("vmrun"), "clone", r.Image, path, "full", "-cloneName=" + r.Name})
		if r.CPUs > 0 {
			settings = append([]vmxSetting{{"numvcpus", strconv.Itoa(r.CPUs)}}, settings...)
		}
		if r.MemoryMB > 0 {
			settings = append([]vmxSetting{{"memsize", strconv.Itoa(r.MemoryMB)}}, settings...)
		}
	default:
		if runtime.GOARCH != "amd64" {
			return Plan{}, fmt.Errorf("new VMware machines need an x86-64 host; copy an existing .vmx instead")
		}
		hardware, err := vmxHardware(r)
		if err != nil {
			return Plan{}, err
		}
		if r.Network == "none" && len(r.Args) == 0 {
			target = ""
		}
		settings = append(hardware, settings...)
		manager := w.binary("vmware-vdiskmanager")
		if r.Image == "" {
			steps = append(steps, []string{manager, "-c", "-s", strconv.Itoa(or(r.DiskGB, 20)) + "GB", "-a", "lsilogic", "-t", "0", disk})
			break
		}
		if !strings.EqualFold(filepath.Ext(r.Image), ".vmdk") {
			return Plan{}, fmt.Errorf("image must be a .vmdk disk or a .vmx machine")
		}
		steps = append(steps, []string{manager, "-r", r.Image, "-t", "0", disk})
		if r.DiskGB > 0 {
			steps = append(steps, []string{manager, "-x", strconv.Itoa(r.DiskGB) + "GB", disk})
		}
	}
	var shown []string
	for _, step := range steps {
		shown = append(shown, Quote(step))
	}
	if len(settings) > 0 {
		verb := "write "
		if clone {
			verb = "set in "
		}
		shown = append(shown, verb+Quote([]string{path})+"\n"+strings.TrimRight(setVMX("", settings), "\n"))
	}
	shown = append(shown, Quote([]string{w.binary("vmrun"), "start", path, "nogui"}))
	return Plan{Command: strings.Join(shown, "\n"), Network: target, Run: func(ctx context.Context) (Result, error) {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return Result{}, err
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return Result{}, err
		}
		if err := w.build(ctx, path, steps, settings, clone); err != nil {
			return Result{}, undo(ctx, err, func(ctx context.Context) error {
				_, _ = w.vmrun(ctx, "stop", path, "hard")
				return os.RemoveAll(dir)
			})
		}
		return Result{Output: r.Name + " is running"}, nil
	}}, nil
}

func (w vmware) build(ctx context.Context, path string, steps [][]string, settings []vmxSetting, clone bool) error {
	for _, step := range steps {
		if _, err := succeed(ctx, w.dir, step...); err != nil {
			return err
		}
	}
	if len(settings) > 0 {
		var current []byte
		if clone {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			current = data
		}
		if err := os.WriteFile(path, []byte(setVMX(string(current), settings)), 0o600); err != nil {
			return err
		}
	}
	_, err := w.vmrun(ctx, "start", path, "nogui")
	return err
}
