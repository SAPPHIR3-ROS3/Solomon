package broker

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type Request struct {
	Action         string         `json:"action"`
	Root           string         `json:"root"`
	Language       string         `json:"language,omitempty"`
	Languages      []string       `json:"languages,omitempty"`
	Paths          []string       `json:"paths,omitempty"`
	Target         session.Target `json:"target"`
	Query          string         `json:"query,omitempty"`
	NewName        string         `json:"newName,omitempty"`
	Kind           string         `json:"kind,omitempty"`
	Title          string         `json:"title,omitempty"`
	Apply          bool           `json:"apply,omitempty"`
	TimeoutSeconds int            `json:"timeoutSeconds"`
	Policy         Policy         `json:"policy"`
	Approved       bool           `json:"approved,omitempty"`
}

const ServerUnavailable = "server_unavailable"

type Response struct {
	ErrorCode  string              `json:"errorCode,omitempty"`
	Server     string              `json:"server,omitempty"`
	Items      []session.Item      `json:"items,omitempty"`
	Operations []session.Operation `json:"operations,omitempty"`
	Incomplete bool                `json:"incomplete,omitempty"`
	Notes      []string            `json:"notes,omitempty"`
	Languages  []Language          `json:"languages,omitempty"`
	Approval   *Approval           `json:"approval,omitempty"`
	Error      string              `json:"error,omitempty"`
}

type Language struct {
	ID        string   `json:"id"`
	Available bool     `json:"available"`
	Running   bool     `json:"running"`
	Command   []string `json:"command,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

type Approval struct {
	Command []string `json:"command"`
	Host    bool     `json:"host"`
}

type Policy struct {
	Managed     bool              `json:"managed,omitempty"`
	Level       string            `json:"level,omitempty"`
	Backend     string            `json:"backend,omitempty"`
	Root        string            `json:"root,omitempty"`
	Files       string            `json:"files,omitempty"`
	Allowed     []string          `json:"allowed,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	WebManaged  bool              `json:"webManaged,omitempty"`
	Web         string            `json:"web,omitempty"`
}

func PolicyOf(ctx context.Context) Policy {
	policy, managed := usage.FromContext(ctx)
	return Policy{
		Managed: managed, Level: policy.Level, Backend: policy.Backend, Root: policy.Root, Files: policy.Files,
		Allowed: policy.Allowed, Environment: policy.Environment, WebManaged: webaccess.Managed(ctx), Web: webaccess.Level(ctx),
	}
}

func (p Policy) unrestricted() bool {
	return (!p.Managed || p.Level == "full") && (!p.WebManaged || p.Web == "open")
}

func (p Policy) host() bool { return p.Managed && p.Level == "ask-execution" }
