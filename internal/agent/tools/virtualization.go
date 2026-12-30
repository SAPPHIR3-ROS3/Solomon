package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const virtualizationDescription = "Manage containers and virtual machines on the user's computer. Sandboxed commands cannot reach these engines. Engines: docker and podman (containers); libvirt, virtualbox and vmware (existing and new VMs of those programs); qemu (VMs that Solomon creates and keeps, without other software, and every other QEMU VM of the user: running ones are listed by their -name, stopped ones once registered). VMs always run without a window. " +
	"Actions: status (which engines are available), list (Resource: containers, images, volumes or networks), stats, inspect, logs, register (qemu), create (creates and starts), start, stop (graceful), restart, pause, resume, kill, remove, exec (containers), pull (containers), snapshots, snapshot, restore, deleteSnapshot (VMs), cli. " +
	"cli covers everything else: Args are passed as they are to docker, podman, virsh, VBoxManage or vmrun, for example [\"compose\",\"up\",\"-d\"] or [\"build\",\"-t\",\"app\",\".\"] from the project root; with qemu they are one monitor command for the VM in Name. Commands have no terminal and no input: use detached and non-interactive options, and headless or nogui to start VMs. " +
	"create, containers: Image, Name, Command, Env, Mounts (Source is a path, or the name of a volume), Ports, Network, MemoryMB, CPUs. " +
	"create, VMs: Image is an existing disk image, which libvirt uses directly and the other engines never modify (vmware takes a .vmdk, or a .vmx to copy a whole machine); without it a new disk of DiskGB is made; ISO is an installer. Networks: user and none for qemu, nat and none for virtualbox, nat, bridged, hostonly and none for vmware, a network name for libvirt. " +
	"register makes an existing QEMU VM available while it is stopped: Name is the value of its -name option, Command is the absolute path of the script or program that starts it in the background, with its arguments. start runs that command as it is, so the VM writes to its own disks. remove only forgets a registered VM and never deletes its files. stop, pause, snapshots and cli need a -qmp unix socket in the options of the VM; kill does not. Snapshots of a running qemu VM include its memory; they need qcow2 or snapshot=on for every writable disk except the UEFI variables, and those of snapshot=on disks are lost when the VM stops. " +
	"Args adds engine options to create and exec: for virtualbox create they are modifyvm options, for vmware create they are .vmx settings such as firmware=efi. " +
	"Ports are \"host:guest\" and listen only on 127.0.0.1 unless an address comes first, such as \"0.0.0.0:8080:80\"; libvirt and vmware do not forward ports. Removing a qemu VM deletes its disk; Volumes also deletes the storage of containers, libvirt and virtualbox VMs, and is required to remove a vmware VM. " +
	"status, list and stats need no approval. Every other action runs on the host: it needs Usage Ask for execution or Full, and Web approval when it can give a guest network access. Only touch containers and VMs that the user named or that you created. exec and cli return the exit code in Exit; the other actions return an error."

const virtualizationSDK = "Virtualization(req VirtualizationRequest, intent string) (VirtualizationResult, error); VirtualizationRequest{Action, Engine, Resource, Name, Image string; Command, Args []string; Env map[string]string; Mounts []VirtualizationMount; Ports []string; Network string; MemoryMB, CPUs, DiskGB int; ISO, Snapshot string; Tail int; Force, Volumes bool; TimeoutSeconds int}; VirtualizationMount{Source, Target string; ReadOnly bool}; VirtualizationResult{Engine, Action, Command string; Exit int; Output string; Truncated bool; Items []VirtualizationItem; Count int}; VirtualizationItem{Engine, Kind, ID, Name, State, Detail, Image, Ports, CPU, Memory, Network, Disk string}"

const virtualizationSearchTerms = "docker podman container containers compose image images volume volumes network virtual machine vm vms libvirt virsh kvm qemu virtualbox vbox vboxmanage oracle vmware vmrun workstation fusion hypervisor virtualization snapshot start stop restart logs exec run build pull register existing"

func execVirtualization(ctx context.Context, env *Env, inv tooling.Invocation) (any, error) {
	var request virtualization.Request
	if err := json.Unmarshal(inv.Args, &request); err != nil {
		return nil, err
	}
	if err := request.Validate(); err != nil {
		return nil, fmt.Errorf("virtualization: %w", err)
	}
	result := map[string]any{"engine": request.Engine, "action": request.Action}
	if request.Action == "status" {
		items := virtualization.Status(ctx)
		result["items"], result["count"] = items, len(items)
		return result, nil
	}
	engine, err := virtualization.Find(request.Engine, env.ProjRoot)
	if err != nil {
		return nil, fmt.Errorf("virtualization: %w", err)
	}
	fail := func(err error) (any, error) {
		return nil, fmt.Errorf("virtualization %s %s: %w", request.Engine, request.Action, err)
	}
	if err := resolveVirtualizationPaths(env, engine, &request); err != nil {
		return fail(err)
	}
	plan, err := engine.Plan(ctx, request)
	if err != nil {
		return fail(err)
	}
	if !request.FreeRead() {
		if err := approveVirtualization(ctx, env, inv, engine, plan); err != nil {
			return fail(err)
		}
	}
	timeout := 2 * time.Minute
	if slices.Contains([]string{"create", "pull", "cli", "snapshot", "restore"}, request.Action) {
		timeout = 10 * time.Minute
	}
	if request.TimeoutSeconds > 0 {
		timeout = time.Duration(request.TimeoutSeconds) * time.Second
	}
	run := func() (any, error) {
		limited, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		outcome, err := plan.Run(limited)
		if err != nil {
			return nil, err
		}
		result["command"], result["exit"], result["output"] = plan.Command, outcome.Exit, outcome.Output
		if outcome.Items != nil {
			result["items"], result["count"] = outcome.Items, len(outcome.Items)
		}
		if outcome.Truncated {
			result["truncated"] = true
		}
		return result, nil
	}
	var value any
	if engine.Kind() == virtualization.KindContainer && slices.Contains([]string{"create", "exec", "cli"}, request.Action) {
		value, err = WithShellChangeTracking(ctx, env, plan.Command, run)
	} else {
		value, err = run()
	}
	if err != nil {
		return fail(err)
	}
	return value, nil
}

func resolveVirtualizationPaths(env *Env, engine virtualization.Engine, request *virtualization.Request) error {
	protected := currentProtectedConfig()
	for _, value := range slices.Concat(request.Args, request.Command) {
		if err := protected.checkArgument(env.ProjRoot, value); err != nil {
			return err
		}
	}
	for i, mount := range request.Mounts {
		if !mount.Bind() {
			continue
		}
		path, err := checkedMutationPath(env, mount.Source)
		if err != nil {
			return err
		}
		request.Mounts[i].Source = path
	}
	files := []*string{&request.ISO}
	if engine.Kind() == virtualization.KindVM {
		files = append(files, &request.Image)
	}
	for _, file := range files {
		if *file == "" {
			continue
		}
		path, err := checkedMutationPath(env, *file)
		if err != nil {
			return err
		}
		*file = path
	}
	return nil
}

func approveVirtualization(ctx context.Context, env *Env, inv tooling.Invocation, engine virtualization.Engine, plan virtualization.Plan) error {
	intent, _ := tooling.ToolIntent(inv.Args)
	arguments, err := json.Marshal(map[string]any{"command": plan.Command, "intent": intent})
	if err != nil {
		return err
	}
	if err := usage.Check(ctx, withParentTool(env, usage.Request{Tool: inv.Name, Arguments: arguments, ToolCallID: inv.ToolCallID, Host: true})); err != nil {
		return err
	}
	if plan.Network == "" {
		return nil
	}
	target := url.URL{Scheme: "direct", Host: engine.Name(), Path: "/" + plan.Network}
	return webaccess.Check(ctx, webaccess.Request{Method: "DIRECT (" + engine.Kind() + " network)", URL: target.String()})
}
