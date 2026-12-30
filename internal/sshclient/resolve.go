package sshclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const maxJumps = 8

type options map[string]string

type Route struct {
	program      string
	options      options
	Destinations []string
}

func (r *Request) Resolve(ctx context.Context) (Route, error) {
	program, err := exec.LookPath("ssh")
	if err != nil {
		return Route{}, errors.New("the OpenSSH client is not installed on this computer")
	}
	route := Route{program: program}
	route.options, err = resolve(ctx, program, r.target()...)
	if err != nil {
		return Route{}, err
	}
	if r.Password+r.Passphrase != "" && route.options.set("proxycommand") {
		return Route{}, errors.New("the SSH configuration reaches this host through a ProxyCommand: that program would run next to the password prompt, so passwords and passphrases are not available. Use a key loaded in the agent, or ProxyJump")
	}
	return route, route.follow(ctx, route.options, 0)
}

func (r *Route) follow(ctx context.Context, current options, depth int) error {
	if depth > maxJumps {
		return errors.New("the SSH configuration has too many jump hosts")
	}
	r.Destinations = append(r.Destinations, net.JoinHostPort(current["hostname"], current["port"]))
	if !current.set("proxyjump") {
		return nil
	}
	for jump := range strings.SplitSeq(current["proxyjump"], ",") {
		target := jump
		if !strings.HasPrefix(jump, "ssh://") {
			target = "ssh://" + jump
		}
		next, err := resolve(ctx, r.program, "--", target)
		if err != nil {
			return err
		}
		if err := r.follow(ctx, next, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (r *Request) target() []string {
	var args []string
	if r.Port != 0 {
		args = append(args, "-p", fmt.Sprint(r.Port))
	}
	if r.Identity != "" {
		args = append(args, "-i", r.Identity)
	}
	host := r.HostName()
	if user, _ := r.split(); user != "" {
		host = user + "@" + host
	}
	return append(args, "--", host)
}

func resolve(ctx context.Context, program string, target ...string) (options, error) {
	cmd := childproc.CommandContext(ctx, program, append([]string{"-T", "-G"}, target...)...)
	output, err := cmd.Output()
	if err != nil {
		detail := err.Error()
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			detail = strings.TrimSpace(string(exit.Stderr))
		}
		return nil, fmt.Errorf("read the SSH configuration: %s", detail)
	}
	resolved := make(options)
	for line := range strings.Lines(string(output)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if _, known := resolved[key]; !known {
			resolved[key] = value
		}
	}
	if resolved["hostname"] == "" || resolved["port"] == "" {
		return nil, errors.New("read the SSH configuration: no destination")
	}
	return resolved, nil
}

func (o options) set(key string) bool {
	return o[key] != "" && !strings.EqualFold(o[key], "none")
}
