package sshtest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

type Server struct {
	Port string
	Path string

	mu        sync.Mutex
	commands  []string
	passwords []string
}

type Options struct {
	Password    string
	Interactive bool
	Key         ssh.PublicKey
	Exec        func(command string, channel ssh.Channel) int
}

func NewKey(t *testing.T, file, passphrase string) ssh.PublicKey {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func Start(t *testing.T, options Options) *Server {
	t.Helper()
	server := &Server{Path: os.Getenv("PATH")}
	config := &ssh.ServerConfig{}
	check := func(value string) (*ssh.Permissions, error) {
		server.mu.Lock()
		server.passwords = append(server.passwords, value)
		server.mu.Unlock()
		if value != options.Password {
			return nil, errors.New("wrong password")
		}
		return nil, nil
	}
	if options.Password != "" && !options.Interactive {
		config.PasswordCallback = func(_ ssh.ConnMetadata, value []byte) (*ssh.Permissions, error) { return check(string(value)) }
	}
	if options.Password != "" && options.Interactive {
		config.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := ask("", "", []string{"Password: "}, []bool{false})
			if err != nil || len(answers) != 1 {
				return nil, errors.New("no answer")
			}
			return check(answers[0])
		}
	}
	if options.Key != nil {
		config.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(key.Marshal(), options.Key.Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		}
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(signer)
	if options.Exec == nil {
		options.Exec = server.run
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	_, server.Port, _ = net.SplitHostPort(listener.Addr().String())
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(conn, config, options.Exec)
		}
	}()
	return server
}

func (s *Server) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...)
}

func (s *Server) Passwords() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.passwords...)
}

func (s *Server) serve(conn net.Conn, config *ssh.ServerConfig, execute func(string, ssh.Channel) int) {
	defer conn.Close()
	_, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() == "direct-tcpip" {
			go forward(incoming)
			continue
		}
		channel, requests, err := incoming.Accept()
		if err != nil {
			return
		}
		go s.session(channel, requests, execute)
	}
}

func (s *Server) session(channel ssh.Channel, requests <-chan *ssh.Request, execute func(string, ssh.Channel) int) {
	for request := range requests {
		_ = request.Reply(request.Type == "exec", nil)
		if request.Type != "exec" {
			continue
		}
		var payload struct{ Command string }
		_ = ssh.Unmarshal(request.Payload, &payload)
		s.mu.Lock()
		s.commands = append(s.commands, payload.Command)
		s.mu.Unlock()
		go func() {
			code := execute(payload.Command, channel)
			_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{uint32(code)}))
			_ = channel.Close()
		}()
	}
}

func forward(incoming ssh.NewChannel) {
	var target struct {
		Host       string
		Port       uint32
		Origin     string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(incoming.ExtraData(), &target); err != nil {
		_ = incoming.Reject(ssh.ConnectionFailed, "bad target")
		return
	}
	remote, err := net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.ParseIP(target.Host), Port: int(target.Port)})
	if err != nil {
		_ = incoming.Reject(ssh.ConnectionFailed, "unreachable")
		return
	}
	channel, requests, err := incoming.Accept()
	if err != nil {
		_ = remote.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	go func() {
		_, _ = io.Copy(remote, channel)
		_ = remote.CloseWrite()
	}()
	_, _ = io.Copy(channel, remote)
	_ = channel.Close()
	_ = remote.Close()
}

func (s *Server) run(command string, channel ssh.Channel) int {
	cmd := exec.Command("sh", "-c", command)
	cmd.Env = append(os.Environ(), "PATH="+s.Path)
	cmd.Stdout, cmd.Stderr = channel, channel.Stderr()
	input, err := cmd.StdinPipe()
	if err != nil {
		return 126
	}
	go func() { _, _ = io.Copy(input, channel); _ = input.Close() }()
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		return 127
	}
	return 0
}

func Client(t *testing.T, config string) {
	t.Helper()
	real, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("requires the OpenSSH client")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "config")
	hosts := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(file, []byte(config+"\nHost *\n  UserKnownHostsFile "+hosts+"\n  GlobalKnownHostsFile /dev/null\n  IdentityAgent none\n  IdentityFile none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\nexec "+real+" -F "+file+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
