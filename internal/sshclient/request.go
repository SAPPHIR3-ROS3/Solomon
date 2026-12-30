package sshclient

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/readable"
)

const (
	DefaultTimeout = 2 * time.Minute
	maxTimeout     = 24 * time.Hour
	maxCommand     = 120 * 1024
	maxWindows     = 30 * 1024
)

var (
	hostPattern = regexp.MustCompile(`^[A-Za-z0-9_\[:][A-Za-z0-9_.:%\[\]-]*$`)
	userPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@+\\-]*\$?$`)
	shells      = []string{"sh", "bash", "powershell", "pwsh"}
)

type Request struct {
	Host             string `json:"host"`
	Script           string `json:"script"`
	Shell            string `json:"shell"`
	Port             int    `json:"port"`
	Identity         string `json:"identity"`
	Password         string `json:"password"`
	Passphrase       string `json:"passphrase"`
	SudoPassword     string `json:"sudoPassword"`
	AcceptNewHostKey bool   `json:"acceptNewHostKey"`
	TimeoutSeconds   int    `json:"timeoutSeconds"`
}

func (r *Request) Validate() error {
	r.Host = strings.TrimSpace(r.Host)
	if r.Shell == "" {
		r.Shell = "sh"
	}
	user, host := r.split()
	switch {
	case r.Host == "":
		return errors.New("Host is required: a name from the SSH configuration, or user@host")
	case !hostPattern.MatchString(host) || strings.Contains(r.Host, "@") && !userPattern.MatchString(user):
		return fmt.Errorf("%q is not a valid host: use a name from the SSH configuration, or user@host, with the port in Port", r.Host)
	case !slices.Contains(shells, r.Shell):
		return fmt.Errorf("Shell must be one of %s", strings.Join(shells, ", "))
	case r.Port < 0 || r.Port > 65535:
		return errors.New("Port must be between 1 and 65535")
	case strings.TrimSpace(r.Script) == "":
		return errors.New("Script is required")
	case strings.ContainsRune(r.Script, 0):
		return errors.New("Script contains a null character")
	case r.SudoPassword != "" && r.windows():
		return errors.New("SudoPassword works only with sh and bash")
	case r.TimeoutSeconds < 0 || r.Timeout() > maxTimeout:
		return errors.New("TimeoutSeconds must be between 1 and 86400")
	}
	limit := maxCommand
	if runtime.GOOS == "windows" {
		limit = maxWindows
	}
	if command, _ := r.remote(); len(command) > limit {
		return fmt.Errorf("Script is too long: it takes %d of the %d bytes that fit in one command", len(command), limit)
	}
	return nil
}

func (r *Request) Timeout() time.Duration {
	if r.TimeoutSeconds == 0 {
		return DefaultTimeout
	}
	return time.Duration(r.TimeoutSeconds) * time.Second
}

func (r *Request) Secrets() []string {
	return slices.DeleteFunc([]string{r.Password, r.Passphrase, r.SudoPassword}, func(reference string) bool { return reference == "" })
}

func (r *Request) HostName() string {
	_, host := r.split()
	return strings.Trim(host, "[]")
}

func (r *Request) Text() string {
	notes := []string{"with " + r.Shell}
	if r.SudoPassword != "" {
		notes = append(notes, "as root through sudo")
	}
	if r.Password != "" {
		notes = append(notes, "login with the password you entered")
	}
	if r.Passphrase != "" {
		notes = append(notes, "key passphrase you entered")
	}
	if r.Identity != "" {
		notes = append(notes, "key "+readable.Visible(r.Identity))
	}
	if r.AcceptNewHostKey {
		notes = append(notes, "trusting the host key if it is new")
	}
	target := r.Host
	if r.Port != 0 {
		target += fmt.Sprintf(" port %d", r.Port)
	}
	return "On " + target + ", " + strings.Join(notes, ", ") + ":\n" + readable.Visible(r.Script)
}

func (r *Request) windows() bool {
	return r.Shell == "powershell" || r.Shell == "pwsh"
}

func (r *Request) split() (user, host string) {
	if at := strings.LastIndex(r.Host, "@"); at >= 0 {
		return r.Host[:at], r.Host[at+1:]
	}
	return "", r.Host
}
