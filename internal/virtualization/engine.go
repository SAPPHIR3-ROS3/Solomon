package virtualization

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	KindContainer = "container"
	KindVM        = "vm"
)

type Item struct {
	Engine  string `json:"engine"`
	Kind    string `json:"kind"`
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	State   string `json:"state,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Image   string `json:"image,omitempty"`
	Ports   string `json:"ports,omitempty"`
	CPU     string `json:"cpu,omitempty"`
	Memory  string `json:"memory,omitempty"`
	Network string `json:"network,omitempty"`
	Disk    string `json:"disk,omitempty"`
}

type Result struct {
	Exit      int
	Output    string
	Truncated bool
	Items     []Item
}

type Plan struct {
	Command string
	Network string
	Run     func(context.Context) (Result, error)
}

type Engine interface {
	Name() string
	Kind() string
	Version(context.Context) (string, error)
	Plan(context.Context, Request) (Plan, error)
}

func Engines(dir string) []Engine {
	return []Engine{
		containers{binary: "docker", dir: dir},
		containers{binary: "podman", dir: dir},
		libvirt{dir: dir},
		qemuEngine{},
		virtualBox{dir: dir},
		vmware{dir: dir},
	}
}

func Find(name, dir string) (Engine, error) {
	var names []string
	for _, engine := range Engines(dir) {
		if engine.Name() == name {
			return engine, nil
		}
		names = append(names, engine.Name())
	}
	if name == "" {
		return nil, fmt.Errorf("engine is required: %s", strings.Join(names, ", "))
	}
	return nil, fmt.Errorf("unknown engine %q; use one of %s", name, strings.Join(names, ", "))
}

func Status(ctx context.Context, dir string) []Item {
	engines := Engines(dir)
	items := make([]Item, len(engines))
	var group sync.WaitGroup
	for i, engine := range engines {
		group.Go(func() {
			probe, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			items[i] = Item{Engine: engine.Name(), Kind: engine.Kind(), Name: engine.Name(), State: "available"}
			version, err := engine.Version(probe)
			items[i].Detail = version
			if err != nil {
				items[i].State, items[i].Detail = "unavailable", err.Error()
			}
		})
	}
	group.Wait()
	return items
}

func unsupported(engine Engine, action, hint string) error {
	return fmt.Errorf("%s does not support %s; %s", engine.Name(), action, hint)
}
