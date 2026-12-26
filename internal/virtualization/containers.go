package virtualization

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

type containers struct {
	binary string
	dir    string
}

type table struct {
	command []string
	fields  []string
	item    func([]string) Item
}

var containerTables = map[string]table{
	"containers": {
		[]string{"ps", "--all", "--no-trunc"}, []string{".ID", ".Names", ".State", ".Status", ".Image", ".Ports"},
		func(row []string) Item {
			return Item{ID: row[0], Name: row[1], State: row[2], Detail: row[3], Image: row[4], Ports: row[5]}
		},
	},
	"images": {
		[]string{"images", "--no-trunc"}, []string{".ID", ".Repository", ".Tag", ".Size"},
		func(row []string) Item { return Item{ID: row[0], Name: row[1] + ":" + row[2], Disk: row[3]} },
	},
	"volumes": {
		[]string{"volume", "ls"}, []string{".Name", ".Driver"},
		func(row []string) Item { return Item{Name: row[0], Detail: row[1]} },
	},
	"networks": {
		[]string{"network", "ls", "--no-trunc"}, []string{".ID", ".Name", ".Driver"},
		func(row []string) Item { return Item{ID: row[0], Name: row[1], Detail: row[2]} },
	},
	"stats": {
		[]string{"stats", "--no-stream", "--no-trunc"}, []string{".ID", ".Name", ".CPUPerc", ".MemUsage", ".NetIO", ".BlockIO"},
		func(row []string) Item {
			return Item{ID: row[0], Name: row[1], State: "running", CPU: row[2], Memory: row[3], Network: row[4], Disk: row[5]}
		},
	},
}

func (c containers) Name() string { return c.binary }

func (c containers) Kind() string { return KindContainer }

func (c containers) Version(ctx context.Context) (string, error) {
	format := "{{.ServerVersion}}"
	if c.binary == "podman" {
		format = "{{.Version.Version}}"
	}
	result, err := succeed(ctx, c.dir, c.binary, "info", "--format", format)
	return strings.TrimSpace(result.Output), err
}

func (c containers) Plan(_ context.Context, r Request) (Plan, error) {
	direct := func(network string, words ...string) (Plan, error) {
		return commandPlan(c.dir, network, r.Action != "exec" && r.Action != "cli", append([]string{c.binary}, words...)...), nil
	}
	switch r.Action {
	case "list":
		resource := r.Resource
		if resource == "" {
			resource = "containers"
		}
		source, ok := containerTables[resource]
		if !ok || resource == "stats" {
			return Plan{}, fmt.Errorf("unknown resource %q; use containers, images, volumes or networks", resource)
		}
		return c.table(source), nil
	case "stats":
		if r.Name != "" {
			return c.table(containerTables["stats"], r.Name), nil
		}
		return c.table(containerTables["stats"]), nil
	case "inspect":
		return direct("", "container", "inspect", r.Name)
	case "logs":
		tail := r.Tail
		if tail == 0 {
			tail = 200
		}
		return direct("", "logs", "--timestamps", "--tail", strconv.Itoa(tail), r.Name)
	case "create":
		words, err := c.run(r)
		if err != nil {
			return Plan{}, err
		}
		network := r.Image
		if r.Network == "none" && len(r.Args) == 0 {
			network = ""
		}
		return direct(network, words...)
	case "start", "restart":
		return direct(r.Name, r.Action, r.Name)
	case "stop", "pause", "kill":
		return direct("", r.Action, r.Name)
	case "resume":
		return direct(r.Name, "unpause", r.Name)
	case "remove":
		words := []string{"rm"}
		if r.Force {
			words = append(words, "--force")
		}
		if r.Volumes {
			words = append(words, "--volumes")
		}
		return direct("", append(words, r.Name)...)
	case "exec":
		environment, err := r.environment()
		if err != nil {
			return Plan{}, err
		}
		words := []string{"exec"}
		for _, entry := range environment {
			words = append(words, "--env", entry)
		}
		return direct(r.Name, slices.Concat(words, r.Args, []string{r.Name}, r.Command)...)
	case "pull":
		return direct(r.Image, "pull", r.Image)
	case "cli":
		return direct(r.Args[0], r.Args...)
	default:
		return Plan{}, unsupported(c, r.Action, "use action cli with commit to save a container as an image")
	}
}

func (c containers) table(source table, names ...string) Plan {
	cells := make([]string, len(source.fields))
	for i, field := range source.fields {
		cells[i] = "{{" + field + "}}"
	}
	words := slices.Concat([]string{c.binary}, source.command, []string{"--format", strings.Join(cells, "\t")}, names)
	return Plan{Command: Quote(words), Run: func(ctx context.Context) (Result, error) {
		result, err := succeed(ctx, c.dir, words...)
		if err != nil {
			return result, err
		}
		items := []Item{}
		for _, row := range rows(result.Output, len(source.fields)) {
			item := source.item(row)
			item.Engine, item.Kind = c.Name(), c.Kind()
			items = append(items, item)
		}
		return Result{Items: items, Truncated: result.Truncated}, nil
	}}
}

func (c containers) run(r Request) ([]string, error) {
	if r.Image == "" {
		return nil, fmt.Errorf("image is required")
	}
	if r.DiskGB != 0 || r.ISO != "" {
		return nil, fmt.Errorf("diskGB and iso apply only to virtual machines")
	}
	words := []string{"run", "--detach", "--name", r.Name}
	if r.Network != "" {
		words = append(words, "--network", r.Network)
	}
	if r.MemoryMB > 0 {
		words = append(words, "--memory", strconv.Itoa(r.MemoryMB)+"m")
	}
	if r.CPUs > 0 {
		words = append(words, "--cpus", strconv.Itoa(r.CPUs))
	}
	for _, value := range r.Ports {
		port, err := ParsePort(value)
		if err != nil {
			return nil, err
		}
		words = append(words, "--publish", net.JoinHostPort(port.Address, strconv.Itoa(port.Host))+":"+strconv.Itoa(port.Guest)+"/"+port.Protocol)
	}
	environment, err := r.environment()
	if err != nil {
		return nil, err
	}
	for _, entry := range environment {
		words = append(words, "--env", entry)
	}
	for _, mount := range r.Mounts {
		if mount.Source == "" || mount.Target == "" || strings.ContainsAny(mount.Source+mount.Target, ",\"\r\n") {
			return nil, fmt.Errorf("a mount needs a source and a target without commas or quotes")
		}
		kind := "volume"
		if mount.Bind() {
			kind = "bind"
		}
		value := "type=" + kind + ",source=" + mount.Source + ",target=" + mount.Target
		if mount.ReadOnly {
			value += ",readonly"
		}
		words = append(words, "--mount", value)
	}
	return slices.Concat(words, r.Args, []string{r.Image}, r.Command), nil
}
