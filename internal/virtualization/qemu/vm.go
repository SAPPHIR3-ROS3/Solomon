package qemu

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type VM struct {
	Name    string
	Machine Machine
	Dir     string
	Process *Process
}

func (v VM) Created() bool { return v.Dir != "" && len(v.Machine.Launch) == 0 }

func (v VM) Registered() bool { return len(v.Machine.Launch) > 0 }

func List() ([]VM, error) {
	base, err := root()
	if err != nil {
		return nil, err
	}
	vms, err := saved(base)
	if err != nil {
		return nil, err
	}
	processes, err := running()
	if err != nil {
		return nil, err
	}
	names := map[string]int{}
	for i, vm := range vms {
		names[vm.Name] = i
	}
	for _, process := range processes {
		if directory, ok := process.keptIn(base); ok {
			if i, known := names[directory]; known && vms[i].Created() {
				vms[i].Process = &process
			}
			continue
		}
		i, taken := names[process.Name]
		if taken && vms[i].Registered() && vms[i].Process == nil {
			vms[i].Process = &process
			continue
		}
		name := process.Name
		if name == "" || taken {
			name = "qemu-" + strconv.Itoa(process.PID)
		}
		names[name] = len(vms)
		vms = append(vms, VM{Name: name, Process: &process})
	}
	return vms, nil
}

func Find(name string) (VM, error) {
	vms, err := List()
	if err != nil {
		return VM{}, err
	}
	for _, vm := range vms {
		if vm.Name == name {
			return vm, nil
		}
	}
	return VM{}, fmt.Errorf("no virtual machine named %q", name)
}

func (v VM) Refresh() (VM, error) {
	fresh, err := Find(v.Name)
	if v.Dir == "" && (err != nil || fresh.Process == nil || fresh.Process.PID != v.Process.PID) {
		return VM{}, ErrStopped
	}
	return fresh, err
}

func (v VM) State(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	monitor, err := v.Dial(ctx)
	switch {
	case errors.Is(err, ErrStopped):
		return "stopped"
	case errors.Is(err, ErrNoMonitor):
		return "running"
	case err != nil:
		return "busy"
	}
	defer monitor.Close()
	status, err := monitor.status()
	if err != nil {
		return "busy"
	}
	return status
}

func (v VM) PowerOff(ctx context.Context) error {
	process, err := v.open(ctx)
	if err != nil {
		return err
	}
	defer process.close()
	if err := v.powerdown(ctx); err != nil && !errors.Is(err, errClosing) && !errors.Is(err, ErrStopped) {
		return err
	}
	return process.wait(ctx)
}

func (v VM) powerdown(ctx context.Context) error {
	return v.WithMonitor(ctx, func(monitor *Monitor) error {
		_, err := monitor.Execute("system_powerdown", nil)
		return err
	})
}

func (v VM) Kill(ctx context.Context) error {
	process, err := v.open(ctx)
	if err != nil {
		return err
	}
	defer process.close()
	if err := process.terminate(); err != nil {
		return err
	}
	return process.wait(ctx)
}

func (v VM) open(ctx context.Context) (processHandle, error) {
	if v.Process == nil {
		conn, pid, err := v.connect(ctx)
		if err != nil {
			return processHandle{}, err
		}
		defer conn.Close()
		return openProcess(pid)
	}
	process, err := openProcess(v.Process.PID)
	if err == nil && !v.Process.alive() {
		process.close()
		return processHandle{}, ErrStopped
	}
	return process, err
}

func (v VM) WithMonitor(ctx context.Context, run func(*Monitor) error) error {
	monitor, err := v.Dial(ctx)
	if err != nil {
		return err
	}
	defer monitor.Close()
	return run(monitor)
}
