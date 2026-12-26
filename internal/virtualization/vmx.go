package virtualization

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type vmxSetting struct {
	key   string
	value string
}

var vmxKey = regexp.MustCompile(`^[A-Za-z0-9_.:]+$`)

func vmxArguments(args []string) ([]vmxSetting, error) {
	var settings []vmxSetting
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		key, value = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"`)
		if !ok || !vmxKey.MatchString(key) || !vmxText(value) {
			return nil, fmt.Errorf("invalid argument %q; vmware expects .vmx settings such as firmware=efi", arg)
		}
		settings = append(settings, vmxSetting{key, value})
	}
	return settings, nil
}

func vmxText(value string) bool {
	return !strings.ContainsAny(value, `"|`) && !strings.ContainsFunc(value, unicode.IsControl)
}

func vmxHardware(r Request) ([]vmxSetting, error) {
	settings := []vmxSetting{
		{".encoding", "UTF-8"}, {"config.version", "8"}, {"virtualHW.version", "16"},
		{"displayName", r.Name}, {"guestOS", "other-64"},
		{"memsize", strconv.Itoa(or(r.MemoryMB, 2048))}, {"numvcpus", strconv.Itoa(or(r.CPUs, 2))},
		{"msg.autoAnswer", "TRUE"}, {"bios.bootOrder", "hdd,cdrom"}, {"floppy0.present", "FALSE"},
		{"pciBridge0.present", "TRUE"},
	}
	for _, bridge := range []string{"pciBridge4", "pciBridge5", "pciBridge6", "pciBridge7"} {
		settings = append(settings, vmxSetting{bridge + ".present", "TRUE"}, vmxSetting{bridge + ".virtualDev", "pcieRootPort"}, vmxSetting{bridge + ".functions", "8"})
	}
	settings = append(settings, vmxSetting{"sata0.present", "TRUE"}, vmxSetting{"sata0:0.present", "TRUE"}, vmxSetting{"sata0:0.fileName", r.Name + ".vmdk"})
	if r.ISO != "" {
		if !vmxText(r.ISO) {
			return nil, fmt.Errorf("the iso path must not contain quotes or vertical bars")
		}
		settings = append(settings, vmxSetting{"sata0:1.present", "TRUE"}, vmxSetting{"sata0:1.deviceType", "cdrom-image"}, vmxSetting{"sata0:1.fileName", r.ISO})
	}
	switch network := or(r.Network, "nat"); network {
	case "none":
		settings = append(settings, vmxSetting{"ethernet0.present", "FALSE"})
	case "nat", "bridged", "hostonly":
		settings = append(settings, vmxSetting{"ethernet0.present", "TRUE"}, vmxSetting{"ethernet0.virtualDev", "e1000"},
			vmxSetting{"ethernet0.connectionType", network}, vmxSetting{"ethernet0.addressType", "generated"})
	default:
		return nil, fmt.Errorf("vmware supports the networks nat, bridged, hostonly and none")
	}
	return settings, nil
}

func setVMX(text string, settings []vmxSetting) string {
	lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
	if text == "" {
		lines = nil
	}
	position := map[string]int{}
	for i, line := range lines {
		if key, _, ok := strings.Cut(line, "="); ok {
			position[strings.ToLower(strings.TrimSpace(key))] = i
		}
	}
	for _, setting := range settings {
		line := setting.key + ` = "` + setting.value + `"`
		key := strings.ToLower(setting.key)
		if at, known := position[key]; known {
			lines[at] = line
			continue
		}
		position[key] = len(lines)
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n") + "\n"
}

func vmxValue(path, name string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		if key, value, ok := strings.Cut(line, "="); ok && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.ToValidUTF8(strings.Trim(strings.TrimSpace(value), `"`), "\uFFFD")
		}
	}
	return ""
}
