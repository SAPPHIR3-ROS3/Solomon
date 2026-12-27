package webaccess

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	shellURLPattern  = regexp.MustCompile(`(?i)\b(?:https?|wss?|ftp)://[^\s'"` + "`" + `<>|;)]+`)
	shellIPPattern   = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
	shellHostPattern = regexp.MustCompile(`^(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*(?::\d{1,5})?$`)
	shellWrappers    = []string{"sudo", "env", "nohup", "time", "exec", "command", "doas", "stdbuf", "nice", "timeout"}
	shellHostTools   = []string{"ssh", "mosh", "sftp", "telnet", "nc", "ncat", "netcat", "ping", "ping6", "traceroute", "tracepath", "mtr", "dig", "nslookup", "host", "whois", "ftp"}
	shellCopyTools   = []string{"scp", "rsync"}
	shellFetchTools  = []string{"curl", "wget", "http", "https", "xh"}
	shellValueFlags  = map[string]string{
		"ssh":  "BbcDEeFIiJLlmOopQRSWw",
		"mosh": "p",
		"sftp": "BbcDFiJloPRSs",
		"scp":  "cDFiJlmoPS",
		"nc":   "IiMmOpqSsTVWwXx",
		"ping": "AacFfIiLlMmpQSstWw",
		"curl": "AbcdDEeFHhKmortTUuwXxYyz",
		"wget": "aABDeiOoPQTtUw",
		"dig":  "bcfkpqtxy",
	}
)

type shellNetwork struct {
	Program string
	Links   []string
	SSH     map[string]sshCall
}

func parseShellNetwork(command string) shellNetwork {
	var result shellNetwork
	add := func(raw string) {
		if link, err := canonical(raw); err == nil && !slices.Contains(result.Links, link) {
			result.Links = append(result.Links, link)
		}
	}
	fallback := ""
	urls := shellURLPattern.FindAllString(command, -1)
	for _, u := range urls {
		add(u)
	}
	for _, ip := range shellIPPattern.FindAllString(command, -1) {
		if !slices.ContainsFunc(urls, func(u string) bool { return strings.Contains(u, ip) }) {
			add("tcp://" + ip)
		}
	}
	for _, segment := range shellSegments(command) {
		program, args := shellProgram(segment)
		if program == "" {
			continue
		}
		for _, host := range shellHosts(program, args) {
			if link, err := canonical(shellHostLink(program, host)); err == nil && usesSSHConfig(program) {
				call := newSSHCall(command, host, segment)
				if known, ok := result.SSH[link]; ok {
					call = known.merge(call)
				}
				if result.SSH == nil {
					result.SSH = make(map[string]sshCall)
				}
				result.SSH[link] = call
			}
			if len(result.Links) == 0 || !slices.ContainsFunc(result.Links, func(link string) bool { return strings.Contains(link, "://"+strings.ToLower(host)) }) {
				add(shellHostLink(program, host))
			}
		}
		if fallback == "" {
			fallback = program
		}
		if result.Program == "" && (isNetworkTool(program) || slices.ContainsFunc(segment, func(token string) bool { return strings.Contains(token, "://") || shellIPPattern.MatchString(token) })) {
			result.Program = program
		}
	}
	if len(result.Links) == 0 {
		return shellNetwork{}
	}
	if result.Program == "" {
		result.Program = fallback
	}
	return result
}

func isNetworkTool(program string) bool {
	return slices.Contains(shellHostTools, program) || slices.Contains(shellCopyTools, program) || slices.Contains(shellFetchTools, program) || program == "git"
}

func shellHostLink(program, host string) string {
	if slices.Contains(shellFetchTools, program) {
		return "http://" + host
	}
	return "tcp://" + host
}

func shellProgram(tokens []string) (string, []string) {
	for i, token := range tokens {
		if token == "" || slices.Contains(shellWrappers, token) || strings.HasPrefix(token, "-") || isAssignment(token) || isNumber(token) {
			continue
		}
		return path.Base(token), tokens[i+1:]
	}
	return "", nil
}

func shellHosts(program string, args []string) []string {
	var hosts []string
	switch {
	case slices.Contains(shellHostTools, program):
		if host := firstOperand(program, args); host != "" {
			hosts = append(hosts, host)
		}
	case slices.Contains(shellCopyTools, program):
		for _, arg := range args {
			if host, _, ok := strings.Cut(arg, ":"); ok && !strings.HasPrefix(arg, "-") && !strings.Contains(arg, "://") && !strings.HasPrefix(arg, "/") {
				hosts = append(hosts, host)
			}
		}
	case slices.Contains(shellFetchTools, program):
		for i := 0; i < len(args); i++ {
			if takesValue(program, args[i]) {
				i++
				continue
			}
			if !strings.HasPrefix(args[i], "-") && !strings.Contains(args[i], "://") && (strings.Contains(args[i], ".") || strings.HasPrefix(args[i], "localhost")) {
				hosts = append(hosts, strings.SplitN(args[i], "/", 2)[0])
			}
		}
	case program == "git":
		for _, arg := range args {
			if host, _, ok := strings.Cut(arg, ":"); ok && strings.Contains(host, "@") && !strings.Contains(arg, "://") {
				hosts = append(hosts, host)
			}
		}
	}
	return slices.DeleteFunc(slices.Compact(cleanHosts(hosts)), func(host string) bool { return !shellHostPattern.MatchString(host) })
}

func cleanHosts(hosts []string) []string {
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		out = append(out, strings.Trim(host, "[]"))
	}
	return out
}

func firstOperand(program string, args []string) string {
	for i := 0; i < len(args); i++ {
		if takesValue(program, args[i]) {
			i++
			continue
		}
		if strings.HasPrefix(args[i], "-") || (program == "dig" && strings.HasPrefix(args[i], "+")) {
			continue
		}
		return strings.TrimPrefix(args[i], "@")
	}
	return ""
}

func takesValue(program, arg string) bool {
	if strings.HasPrefix(arg, "--") {
		long := []string{"--header", "--data", "--data-raw", "--data-binary", "--data-urlencode", "--request", "--output", "--user", "--user-agent", "--form", "--cookie", "--proxy", "--max-time", "--connect-timeout", "--write-out", "--config", "--cert", "--key", "--referer", "--output-document", "--post-data", "--timeout"}
		return !strings.Contains(arg, "=") && slices.Contains(long, arg)
	}
	flags := shellValueFlags[program]
	if program == "ncat" || program == "netcat" {
		flags = shellValueFlags["nc"]
	}
	if program == "ping6" {
		flags = shellValueFlags["ping"]
	}
	return len(arg) == 2 && arg[0] == '-' && strings.ContainsRune(flags, rune(arg[1]))
}

func isAssignment(token string) bool {
	name, _, ok := strings.Cut(token, "=")
	return ok && name != "" && !strings.ContainsAny(name, "/:.-")
}

func isNumber(token string) bool {
	return token[0] >= '0' && token[0] <= '9' && strings.Trim(token, "0123456789.smhd") == ""
}

func shellSegments(command string) [][]string {
	var segments [][]string
	var tokens []string
	var current strings.Builder
	inToken := false
	flush := func() {
		if inToken {
			tokens = append(tokens, current.String())
			current.Reset()
			inToken = false
		}
	}
	split := func() {
		flush()
		if len(tokens) > 0 {
			segments = append(segments, tokens)
		}
		tokens = nil
	}
	var quote rune
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\\' && quote == '"' && i+1 < len(runes) {
				i++
				current.WriteRune(runes[i])
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inToken = r, true
		case r == '\\' && i+1 < len(runes):
			i++
			current.WriteRune(runes[i])
			inToken = true
		case r == ' ' || r == '\t':
			flush()
		case r == '\n' || r == ';' || r == '|' || r == '(' || r == ')':
			split()
		case r == '&':
			if i+1 < len(runes) && runes[i+1] == '&' {
				i++
				split()
			} else if current.Len() > 0 && strings.HasSuffix(current.String(), ">") {
				current.WriteRune(r)
			} else {
				split()
			}
		default:
			current.WriteRune(r)
			inToken = true
		}
	}
	split()
	return segments
}
