package qemu

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

type diskSnapshot struct {
	Name      string `json:"name"`
	StateSize int64  `json:"vm-state-size"`
	Seconds   int64  `json:"date-sec"`
}

type disk struct {
	name      string
	node      string
	snapshots []diskSnapshot
}

func (d disk) find(name string) (diskSnapshot, bool) {
	i := slices.IndexFunc(d.snapshots, func(s diskSnapshot) bool { return s.Name == name })
	if i < 0 {
		return diskSnapshot{}, false
	}
	return d.snapshots[i], true
}

func (m *Monitor) disks() (disks []disk, unsupported []string, err error) {
	raw, err := m.Execute("query-block", nil)
	if err != nil {
		return nil, nil, err
	}
	var blocks []struct {
		Device   string `json:"device"`
		Path     string `json:"qdev"`
		Inserted *struct {
			ReadOnly bool   `json:"ro"`
			Format   string `json:"drv"`
			Node     string `json:"node-name"`
			File     string `json:"file"`
			Image    struct {
				Snapshots []diskSnapshot `json:"snapshots"`
			} `json:"image"`
		} `json:"inserted"`
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, nil, err
	}
	for _, block := range blocks {
		if block.Inserted == nil || block.Inserted.ReadOnly {
			continue
		}
		name := block.Device
		if name == "" {
			name = block.Inserted.Node
		}
		if block.Inserted.Format == "qcow2" {
			disks = append(disks, disk{name, block.Inserted.Node, block.Inserted.Image.Snapshots})
			continue
		}
		firmware, err := m.firmware(block.Path)
		if err != nil {
			return nil, nil, err
		}
		if !firmware {
			unsupported = append(unsupported, fmt.Sprintf("%s (%s, %s)", name, block.Inserted.File, block.Inserted.Format))
		}
	}
	return disks, unsupported, nil
}

func (m *Monitor) firmware(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	raw, err := m.Execute("qom-get", map[string]any{"path": path, "property": "type"})
	return string(raw) == `"cfi.pflash01"`, err
}

func (m *Monitor) snapshotDisks() ([]disk, error) {
	disks, unsupported, err := m.disks()
	if err != nil {
		return nil, err
	}
	if len(unsupported) > 0 {
		return nil, fmt.Errorf("these writable disks cannot hold snapshots: %s; start the virtual machine with them in qcow2 format, or with snapshot=on or readonly=on in their -drive option", strings.Join(unsupported, ", "))
	}
	if len(disks) == 0 {
		return nil, fmt.Errorf("the virtual machine has no writable qcow2 disk to hold snapshots")
	}
	return disks, nil
}

func (m *Monitor) snapshotJob(command, name string, disks []disk, state string) error {
	nodes := make([]string, len(disks))
	for i, disk := range disks {
		nodes[i] = disk.node
	}
	arguments := map[string]any{"tag": name, "devices": nodes}
	if state != "" {
		arguments["vmstate"] = state
	}
	return m.job(command, arguments)
}

func (m *Monitor) Snapshots() (string, error) {
	disks, _, err := m.disks()
	if err != nil {
		return "", err
	}
	var output strings.Builder
	seen := map[string]bool{}
	for _, owner := range disks {
		for _, snapshot := range owner.snapshots {
			if seen[snapshot.Name] {
				continue
			}
			seen[snapshot.Name] = true
			var size int64
			var missing []string
			for _, disk := range disks {
				if saved, ok := disk.find(snapshot.Name); ok {
					size = max(size, saved.StateSize)
				} else {
					missing = append(missing, disk.name)
				}
			}
			content := "disks only"
			if size > 0 {
				content = fmt.Sprintf("disks and memory (%d MB)", size>>20)
			}
			if len(missing) > 0 {
				content += ", missing from " + strings.Join(missing, ", ")
			}
			fmt.Fprintf(&output, "%s  %s  %s\n", snapshot.Name, time.Unix(snapshot.Seconds, 0).Format(time.DateTime), content)
		}
	}
	return output.String(), nil
}

func (m *Monitor) SaveSnapshot(name string) error {
	disks, err := m.snapshotDisks()
	if err != nil {
		return err
	}
	for _, disk := range disks {
		if _, exists := disk.find(name); exists {
			return fmt.Errorf("snapshot %q already exists on disk %s; delete it first or use another name", name, disk.name)
		}
	}
	err = m.snapshotJob("snapshot-save", name, disks, disks[0].node)
	if err != nil && strings.Contains(err.Error(), "invtsc") {
		return fmt.Errorf("%w; start the virtual machine with a fixed tsc-frequency in its -cpu option", err)
	}
	return err
}

func (m *Monitor) RestoreSnapshot(name string) error {
	disks, err := m.snapshotDisks()
	if err != nil {
		return err
	}
	state := ""
	for _, disk := range disks {
		snapshot, exists := disk.find(name)
		if !exists {
			return fmt.Errorf("snapshot %q is not on disk %s; disks started with snapshot=on lose their snapshots when the virtual machine stops", name, disk.name)
		}
		if snapshot.StateSize > 0 {
			state = disk.node
		}
	}
	if state == "" {
		return fmt.Errorf("snapshot %q was taken while the virtual machine was off and has no memory; stop the virtual machine before restoring it", name)
	}
	if err := m.snapshotJob("snapshot-load", name, disks, state); err != nil {
		if status, _ := m.status(); status == "restore-vm" {
			return fmt.Errorf("%w; the virtual machine is halted with an incomplete state: restore another snapshot, or use action kill", err)
		}
		return err
	}
	return nil
}

func (m *Monitor) DeleteSnapshot(name string) error {
	disks, _, err := m.disks()
	if err != nil {
		return err
	}
	disks = slices.DeleteFunc(disks, func(d disk) bool {
		_, exists := d.find(name)
		return !exists
	})
	if len(disks) == 0 {
		return fmt.Errorf("no snapshot named %q", name)
	}
	return m.snapshotJob("snapshot-delete", name, disks, "")
}
