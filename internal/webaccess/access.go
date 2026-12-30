package webaccess

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

type Request struct {
	Kind       string          `json:"kind,omitempty"`
	Tool       string          `json:"tool,omitempty"`
	Arguments  json.RawMessage `json:"arguments,omitempty"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	ParentTool string          `json:"parentTool,omitempty"`
	Host       bool            `json:"host,omitempty"`
	URL        string          `json:"url,omitempty"`
	Command    string          `json:"command,omitempty"`
	Program    string          `json:"program,omitempty"`
	Address    string          `json:"address,omitempty"`
	Intent     string          `json:"intent,omitempty"`
	Summary    string          `json:"summary,omitempty"`
	Sections   []string        `json:"sections,omitempty"`
	Reusable   bool            `json:"reusable,omitempty"`
	AllChats   bool            `json:"allChats,omitempty"`
	Background bool            `json:"background,omitempty"`
	Method     string          `json:"method,omitempty"`
	Redirects  []Redirect      `json:"redirects,omitempty"`
}

type Redirect struct {
	Kind   string `json:"kind,omitempty"`
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
}

type Approver func(context.Context, Request, string) error

type policy struct {
	level   string
	approve Approver
}

type contextKey struct{}
type intentKey struct{}
type backgroundKey struct{}

func WithIntent(ctx context.Context, intent string) context.Context {
	if intent = strings.TrimSpace(intent); intent != "" {
		return context.WithValue(ctx, intentKey{}, intent)
	}
	return ctx
}

func WithBackground(ctx context.Context, background func() bool) context.Context {
	return context.WithValue(ctx, backgroundKey{}, background)
}

func InBackground(ctx context.Context) bool {
	background, _ := ctx.Value(backgroundKey{}).(func() bool)
	return background != nil && background()
}

func Level(ctx context.Context) string {
	access, _ := ctx.Value(contextKey{}).(policy)
	return access.level
}

func WithPolicy(ctx context.Context, level string, approve Approver) context.Context {
	if _, ok := ctx.Value(contextKey{}).(policy); ok {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, policy{level, approve})
}

func InheritPolicy(ctx, source context.Context) context.Context {
	if source != nil {
		if access, ok := source.Value(contextKey{}).(policy); ok {
			return WithPolicy(ctx, access.level, access.approve)
		}
	}
	return ctx
}

func Managed(ctx context.Context) bool {
	_, ok := ctx.Value(contextKey{}).(policy)
	return ok
}

func Open(ctx context.Context) bool {
	access, ok := ctx.Value(contextKey{}).(policy)
	if !ok {
		return true
	}
	_, err := agentpermissions.Active().ResolveWebAccess(access.level)
	return access.level == "open" && err == nil
}

func Check(ctx context.Context, req Request) error {
	access, ok := ctx.Value(contextKey{}).(policy)
	if !ok {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := agentpermissions.Active().ResolveWebAccess(access.level); err != nil {
		return err
	}
	if access.level == "none" {
		return fmt.Errorf("web access is disabled: this chat's Web permission is None, so %s was not sent", describe(req))
	}
	normalized, err := canonical(req.URL)
	if err != nil {
		return err
	}
	req.URL = normalized
	if req.Method == "" {
		req.Method = http.MethodGet
	}
	req.Reusable = true
	req.Sections = sections(normalized)
	if access.level == "open" {
		return nil
	}
	if access.approve == nil {
		return fmt.Errorf("web access requires approval on a supported chat surface: %s was not sent", describe(req))
	}
	return access.approve(ctx, req, access.level)
}

func ForRequest(req *http.Request, via []*http.Request) Request {
	access := Request{URL: req.URL.String(), Method: req.Method}
	if len(via) == 0 {
		return access
	}
	prior, _ := via[0].Context().Value(redirectKey{}).(*[]Redirect)
	if prior == nil {
		return access
	}
	status := 0
	if req.Response != nil {
		status = req.Response.StatusCode
	}
	*prior = append(*prior, Redirect{From: via[len(via)-1].URL.String(), To: req.URL.String(), Status: status})
	access.Redirects = append([]Redirect(nil), (*prior)...)
	return access
}

type redirectKey struct{}

func TrackRedirects(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), redirectKey{}, new([]Redirect)))
}

func Redirects(req *http.Request) []Redirect {
	history, _ := req.Context().Value(redirectKey{}).(*[]Redirect)
	if history == nil {
		return nil
	}
	return *history
}

func canonical(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ws" && u.Scheme != "wss" && u.Scheme != "tcp" && u.Scheme != "udp" && u.Scheme != "direct") {
		return "", fmt.Errorf("web access requires a valid HTTP, WebSocket, TCP, UDP, or direct URL without credentials")
	}
	endpoint := path.Clean(u.Path)
	if endpoint == "/__solomon" || strings.HasPrefix(endpoint, "/__solomon/") {
		return "", fmt.Errorf("Solomon control endpoints are reserved for the user interface")
	}

	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func sections(raw string) []string {
	u, _ := url.Parse(raw)
	path := u.EscapedPath()
	if !safeSectionPath(path) {
		return nil
	}
	for _, part := range strings.Split(path, "/") {
		if part == "." || part == ".." {
			return nil
		}
	}
	u.RawQuery, u.RawPath, u.ForceQuery = "", "", false
	u.Path = strings.TrimSuffix(u.Path, "/")
	if !strings.HasSuffix(path, "/") && strings.Count(u.Path, "/") > 1 {
		u.Path = u.Path[:strings.LastIndex(u.Path, "/")]
	}
	var candidates []string
	for {
		candidates = append(candidates, u.String())
		if u.Path == "" {
			return candidates
		}
		u.Path = u.Path[:strings.LastIndex(u.Path, "/")]
	}
}

type Grant struct {
	Chat     string `json:"chat,omitempty"`
	URL      string `json:"url"`
	Section  bool   `json:"section"`
	Command  string `json:"command,omitempty"`
	Host     bool   `json:"host,omitempty"`
	AllChats bool   `json:"allChats,omitempty"`
}

func (grant Grant) Label() string {
	if grant.AllChats {
		return "chats and memories of all projects"
	}
	return strings.TrimSpace(grant.URL + " " + grant.Command)
}

func (grant Grant) Matches(req Request) bool {
	if grant.AllChats || req.AllChats {
		return grant.AllChats && req.AllChats && req.Reusable
	}
	if !req.Reusable || grant.Command != req.Command || (grant.Command != "" && grant.Host != req.Host) {
		return false
	}
	if !grant.Section {
		return grant.URL == req.URL
	}
	target, err := url.Parse(req.URL)
	if err != nil || !safeSectionPath(target.EscapedPath()) {
		return false
	}
	for _, part := range strings.Split(target.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	base, err := url.Parse(grant.URL)
	if err != nil || base.Scheme != target.Scheme || base.Host != target.Host {
		return false
	}
	return target.Path == base.Path || strings.HasPrefix(target.Path, base.Path+"/")
}

func safeSectionPath(path string) bool {
	return !strings.ContainsAny(path, "%\\;") && !strings.Contains(path, "//")
}

func DomainBlocked(host string, rules []string) (bool, string) {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || len(rules) == 0 {
		return false, ""
	}
	for _, rule := range rules {
		rule = strings.TrimSpace(strings.ToLower(rule))
		if rule == "" {
			continue
		}
		if host == rule {
			return true, rule
		}
		if strings.HasPrefix(rule, ".") {
			if strings.HasSuffix(host, rule) {
				return true, rule
			}
			continue
		}
		if strings.HasSuffix(host, "."+rule) {
			return true, rule
		}
	}
	return false, ""
}
