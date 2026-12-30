package sshclient

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	askpassEnv     = "SOLOMON_SSH_ASKPASS"
	askpassTimeout = 10 * time.Second
	maxPrompt      = 4096
)

var (
	passwordPrompt    = regexp.MustCompile(`^(.+)'s password: ?$`)
	interactivePrompt = regexp.MustCompile(`(?is)^\((.+?)\) .*password`)
	passphrasePrompt  = regexp.MustCompile(`^Enter passphrase for key '.*': ?$`)
)

type UseSecret func(reference string, use func([]byte) error) error

type prompter struct {
	dir        string
	listener   net.Listener
	account    string
	password   string
	passphrase string
	use        UseSecret

	mu       sync.Mutex
	answered map[string]bool
}

func startPrompter(request *Request, account string, use UseSecret) (*prompter, error) {
	dir, err := os.MkdirTemp("", "solomon-ask-")
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("prepare the password prompt: %w", err)
	}
	p := &prompter{dir: dir, listener: listener, account: account, password: request.Password, passphrase: request.Passphrase, use: use, answered: make(map[string]bool)}
	go p.serve()
	return p, nil
}

func (p *prompter) close() {
	_ = p.listener.Close()
	_ = os.RemoveAll(p.dir)
}

func (p *prompter) env(executable string) []string {
	return []string{
		askpassEnv + "=" + p.listener.Addr().String(),
		"SSH_ASKPASS=" + executable, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=solomon",
	}
}

func (p *prompter) serve() {
	for {
		conn, err := p.listener.Accept()
		if err != nil {
			return
		}
		go p.answer(conn)
	}
}

func (p *prompter) answer(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(askpassTimeout))
	prompt, err := bufio.NewReader(io.LimitReader(conn, maxPrompt)).ReadString(0)
	if err != nil {
		return
	}
	if reference := p.claim(strings.TrimSuffix(prompt, "\x00")); reference != "" {
		_ = p.use(reference, func(value []byte) error {
			_, err := conn.Write(value)
			return err
		})
	}
}

func (p *prompter) claim(prompt string) string {
	reference, key := p.match(prompt)
	p.mu.Lock()
	defer p.mu.Unlock()
	if reference == "" || p.answered[key] {
		return ""
	}
	p.answered[key] = true
	return reference
}

func (p *prompter) match(prompt string) (reference, key string) {
	if passphrasePrompt.MatchString(prompt) {
		return p.passphrase, prompt
	}
	for _, pattern := range []*regexp.Regexp{passwordPrompt, interactivePrompt} {
		if found := pattern.FindStringSubmatch(prompt); found != nil && strings.EqualFold(found[1], p.account) {
			return p.password, "password"
		}
	}
	return "", ""
}

func AskpassRequested() bool {
	return os.Getenv(askpassEnv) != "" && len(os.Args) == 2
}

func Askpass() int {
	conn, err := net.Dial("unix", os.Getenv(askpassEnv))
	if err != nil {
		return 1
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(askpassTimeout))
	if _, err := conn.Write([]byte(os.Args[1] + "\x00")); err != nil {
		return 1
	}
	value, err := io.ReadAll(io.LimitReader(conn, maxPrompt))
	defer clear(value)
	if err != nil && !errors.Is(err, io.EOF) || len(value) == 0 {
		return 1
	}
	if _, err := os.Stdout.Write(append(value, '\n')); err != nil {
		return 1
	}
	return 0
}
