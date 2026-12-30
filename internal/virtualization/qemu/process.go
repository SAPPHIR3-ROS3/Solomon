package qemu

import (
	"path/filepath"
	"strings"
)

type Process struct {
	PID     int
	Name    string
	Args    []string
	socket  string
	serial  string
	pidFile string
}

func parseProcess(pid int, args []string) Process {
	process := Process{PID: pid, Args: args}
	sockets := map[string]string{}
	control := ""
	for i := 1; i+1 < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			continue
		}
		value := args[i+1]
		switch strings.TrimLeft(args[i], "-") {
		case "name":
			process.Name = option(value, "guest")
		case "pidfile":
			if process.pidFile == "" {
				process.pidFile = value
			}
		case "serial":
			if path, ok := strings.CutPrefix(value, "file:"); ok {
				process.serial = option(path, "")
			}
		case "qmp", "qmp-pretty":
			if path, ok := strings.CutPrefix(value, "unix:"); ok && process.socket == "" {
				process.socket = option(path, "")
			}
		case "chardev":
			if option(value, "") == "socket" {
				sockets[option(value, "id")] = option(value, "path")
			}
		case "mon":
			if option(value, "mode") == "control" {
				control = option(value, "chardev")
			}
		default:
			continue
		}
		i++
	}
	if process.socket == "" && control != "" {
		process.socket = sockets[control]
	}
	return process
}

func option(value, key string) string {
	const comma = "\x00"
	for i, field := range strings.Split(strings.ReplaceAll(value, ",,", comma), ",") {
		field = strings.ReplaceAll(field, comma, ",")
		name, content, named := strings.Cut(field, "=")
		switch {
		case key == "" && i == 0:
			return field
		case named && name == key:
			return content
		case i == 0 && !named:
			if key == "guest" || key == "chardev" {
				return field
			}
		}
	}
	return ""
}

func (p Process) keptIn(base string) (string, bool) {
	directory := filepath.Dir(p.pidFile)
	return filepath.Base(directory), filepath.Dir(directory) == base
}
