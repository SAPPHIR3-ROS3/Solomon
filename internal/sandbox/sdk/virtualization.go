package sdk

import "encoding/json"

type VirtualizationMount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type VirtualizationRequest struct {
	Action         string                `json:"action"`
	Engine         string                `json:"engine,omitempty"`
	Resource       string                `json:"resource,omitempty"`
	Name           string                `json:"name,omitempty"`
	Image          string                `json:"image,omitempty"`
	Command        []string              `json:"command,omitempty"`
	Args           []string              `json:"args,omitempty"`
	Env            map[string]string     `json:"env,omitempty"`
	Mounts         []VirtualizationMount `json:"mounts,omitempty"`
	Ports          []string              `json:"ports,omitempty"`
	Network        string                `json:"network,omitempty"`
	MemoryMB       int                   `json:"memoryMB,omitempty"`
	CPUs           int                   `json:"cpus,omitempty"`
	DiskGB         int                   `json:"diskGB,omitempty"`
	ISO            string                `json:"iso,omitempty"`
	Snapshot       string                `json:"snapshot,omitempty"`
	Tail           int                   `json:"tail,omitempty"`
	Force          bool                  `json:"force,omitempty"`
	Volumes        bool                  `json:"volumes,omitempty"`
	TimeoutSeconds int                   `json:"timeoutSeconds,omitempty"`
}

type VirtualizationItem struct {
	Engine  string `json:"engine"`
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Detail  string `json:"detail"`
	Image   string `json:"image"`
	Ports   string `json:"ports"`
	CPU     string `json:"cpu"`
	Memory  string `json:"memory"`
	Network string `json:"network"`
	Disk    string `json:"disk"`
}

type VirtualizationResult struct {
	Engine    string               `json:"engine"`
	Action    string               `json:"action"`
	Command   string               `json:"command"`
	Exit      int                  `json:"exit"`
	Output    string               `json:"output"`
	Truncated bool                 `json:"truncated"`
	Items     []VirtualizationItem `json:"items"`
	Count     int                  `json:"count"`
}

func Virtualization(request VirtualizationRequest, intent string) (VirtualizationResult, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return VirtualizationResult{}, err
	}
	var args map[string]any
	if err := json.Unmarshal(data, &args); err != nil {
		return VirtualizationResult{}, err
	}
	args["intent"] = intent
	raw, err := callTool("virtualization", args)
	if err != nil {
		return VirtualizationResult{}, err
	}
	var result VirtualizationResult
	err = json.Unmarshal(raw, &result)
	return result, err
}
