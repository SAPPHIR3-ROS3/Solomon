package qemu

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	System = "qemu-system-x86_64"
	Image  = "qemu-img"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,39}$`)

type Machine struct {
	Name     string   `json:"name"`
	Image    string   `json:"image,omitempty"`
	ISO      string   `json:"iso,omitempty"`
	DiskGB   int      `json:"diskGB,omitempty"`
	MemoryMB int      `json:"memoryMB"`
	CPUs     int      `json:"cpus"`
	Forwards []string `json:"forwards,omitempty"`
	Offline  bool     `json:"offline,omitempty"`
	Args     []string `json:"args,omitempty"`
}

func root() (string, error) {
	home, err := paths.SolomonHome()
	return filepath.Join(home, "vms"), err
}

func Dir(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("invalid name %q; use up to 40 letters, digits, dots, dashes and underscores", name)
	}
	base, err := root()
	return filepath.Join(base, name), err
}

func Load(name string) (Machine, string, error) {
	dir, err := Dir(name)
	if err != nil {
		return Machine{}, "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, "machine.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Machine{}, "", fmt.Errorf("no virtual machine named %q", name)
	}
	if err != nil {
		return Machine{}, "", err
	}
	var machine Machine
	err = json.Unmarshal(data, &machine)
	return machine, dir, err
}

func List() ([]Machine, error) {
	base, err := root()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var machines []Machine
	for _, entry := range entries {
		if machine, _, err := Load(entry.Name()); err == nil {
			machines = append(machines, machine)
		}
	}
	return machines, nil
}

func (m Machine) Save(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("a virtual machine named %q already exists", m.Name)
		}
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "machine.json"), data, 0o600)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}
	return nil
}

func Disk(dir string) string { return filepath.Join(dir, "disk.qcow2") }

func Serial(dir string) string { return filepath.Join(dir, "serial.log") }

func (m Machine) DiskCommand(dir string) ([]string, error) {
	words := []string{Image, "create", "-q", "-f", "qcow2"}
	if m.Image != "" {
		format, err := diskFormat(m.Image)
		if err != nil {
			return nil, err
		}
		words = append(words, "-b", m.Image, "-F", format)
	}
	words = append(words, Disk(dir))
	if m.DiskGB > 0 {
		words = append(words, strconv.Itoa(m.DiskGB)+"G")
	}
	return words, nil
}

func (m Machine) StartCommand(dir string) []string {
	words := []string{
		System, "-name", escape(m.Name), "-machine", "q35,accel=kvm:tcg", "-cpu", "max",
		"-m", strconv.Itoa(m.MemoryMB), "-smp", strconv.Itoa(m.CPUs), "-display", "none", "-boot", "order=cd",
		"-drive", "file=" + escape(Disk(dir)) + ",format=qcow2,if=ide,index=0,media=disk",
	}
	if m.ISO != "" {
		words = append(words, "-drive", "file="+escape(m.ISO)+",format=raw,if=ide,index=1,media=cdrom,readonly=on")
	}
	if m.Offline {
		words = append(words, "-nic", "none")
	} else {
		network := "user,id=net0"
		for _, forward := range m.Forwards {
			network += ",hostfwd=" + forward
		}
		words = append(words, "-netdev", network, "-device", "e1000e,netdev=net0")
	}
	words = append(words,
		"-serial", "file:"+escape(Serial(dir)), "-pidfile", filepath.Join(dir, "pid"),
		"-qmp", "unix:"+escape(socket(dir))+",server=on,wait=off", "-daemonize")
	return append(words, m.Args...)
}

func escape(value string) string { return strings.ReplaceAll(value, ",", ",,") }

func State(ctx context.Context, name string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	monitor, err := Dial(ctx, name)
	if errors.Is(err, ErrStopped) {
		return "stopped"
	}
	if err != nil {
		return "busy"
	}
	defer monitor.Close()
	var status struct {
		Status string `json:"status"`
	}
	if raw, err := monitor.Execute("query-status", nil); err != nil || json.Unmarshal(raw, &status) != nil {
		return "busy"
	}
	return status.Status
}

func diskFormat(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	header := make([]byte, 68)
	if _, err := io.ReadFull(file, header); err != nil {
		return "", fmt.Errorf("%s is not a disk image: %w", path, err)
	}
	switch {
	case string(header[:4]) == "QFI\xfb":
		return "qcow2", nil
	case string(header[:4]) == "KDMV":
		return "vmdk", nil
	case string(header[:8]) == "vhdxfile":
		return "vhdx", nil
	case binary.LittleEndian.Uint32(header[64:]) == 0xbeda107f:
		return "vdi", nil
	}
	return "raw", nil
}
