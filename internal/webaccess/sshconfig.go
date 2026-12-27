package webaccess

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

type SSHTarget struct {
	HostName string
	Proxied  bool
	Unknown  bool
}

type sshMatch int

const (
	sshSkipped sshMatch = iota
	sshUncertain
	sshApplies
)

type sshReader struct {
	host     string
	base     string
	target   SSHTarget
	proxySet bool
}

func ReadSSHTarget(host string, configs ...string) SSHTarget {
	reader := sshReader{host: host}
	for _, config := range configs {
		reader.base = filepath.Dir(config)
		reader.read(config, sshApplies, 0)
	}
	return reader.target
}

func (r *sshReader) read(file string, outer sshMatch, depth int) {
	data, err := os.ReadFile(file)
	if err != nil || depth > 16 {
		return
	}
	state := outer
	for line := range strings.Lines(string(data)) {
		keyword, args := sshDirective(line)
		switch keyword {
		case "host":
			state = min(outer, matchSSHHost(r.host, args))
		case "match":
			state = min(outer, sshUncertain)
			if len(args) == 1 && strings.EqualFold(args[0], "all") {
				state = outer
			}
		case "include":
			if state != sshSkipped {
				r.include(args, state, depth)
			}
		case "hostname", "proxyjump", "proxycommand":
			if len(args) > 0 {
				r.set(keyword, args[0], state)
			}
		}
	}
}

func (r *sshReader) set(keyword, value string, state sshMatch) {
	isSet := r.proxySet
	if keyword == "hostname" {
		isSet = r.target.HostName != ""
	}
	if isSet || state == sshSkipped {
		return
	}
	if state == sshUncertain {
		r.target.Unknown = true
		return
	}
	if keyword == "hostname" {
		r.target.HostName = value
		return
	}
	r.proxySet = true
	r.target.Proxied = !strings.EqualFold(value, "none")
}

func (r *sshReader) include(patterns []string, state sshMatch, depth int) {
	for _, pattern := range patterns {
		if rest, ok := strings.CutPrefix(pattern, "~/"); ok {
			pattern = filepath.Join(filepath.Dir(r.base), rest)
			if home := userHome(); home != "" {
				pattern = filepath.Join(home, rest)
			}
		} else if !filepath.IsAbs(pattern) {
			pattern = filepath.Join(r.base, pattern)
		}
		files, _ := filepath.Glob(pattern)
		for _, file := range files {
			r.read(file, state, depth+1)
		}
	}
}

func matchSSHHost(host string, patterns []string) sshMatch {
	state := sshSkipped
	for _, pattern := range patterns {
		pattern, negated := strings.CutPrefix(pattern, "!")
		if ok, err := path.Match(pattern, host); err != nil || !ok {
			continue
		}
		if negated {
			return sshSkipped
		}
		state = sshApplies
	}
	return state
}

func sshDirective(line string) (string, []string) {
	line = strings.TrimSpace(line)
	end := strings.IndexAny(line, " \t=")
	if end < 0 || line[0] == '#' {
		return "", nil
	}
	keyword := strings.ToLower(line[:end])
	rest := strings.TrimPrefix(strings.TrimSpace(line[end:]), "=")
	var args []string
	for index, part := range strings.Split(rest, "\"") {
		if index%2 == 1 {
			args = append(args, part)
			continue
		}
		for _, arg := range strings.Fields(part) {
			if arg[0] == '#' {
				return keyword, args
			}
			args = append(args, arg)
		}
	}
	return keyword, args
}
