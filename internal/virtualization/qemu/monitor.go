package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

var ErrStopped = errors.New("the virtual machine is not running")

type Monitor struct {
	conn    net.Conn
	decoder *json.Decoder
	release func() bool
	ctx     context.Context
	dir     string
}

func socket(dir string) string { return filepath.Join(dir, "monitor.sock") }

func Dial(ctx context.Context, name string) (*Monitor, error) {
	_, dir, err := Load(name)
	if err != nil {
		return nil, err
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socket(dir))
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, ErrStopped
	}
	if err != nil {
		return nil, err
	}
	monitor := &Monitor{conn: conn, decoder: json.NewDecoder(conn), ctx: ctx, dir: dir}
	monitor.release = context.AfterFunc(ctx, func() { _ = conn.Close() })
	var greeting json.RawMessage
	if err := monitor.decoder.Decode(&greeting); err != nil {
		monitor.Close()
		return nil, monitor.failure(err)
	}
	if _, err := monitor.Execute("qmp_capabilities", nil); err != nil {
		monitor.Close()
		return nil, err
	}
	return monitor, nil
}

func (m *Monitor) Close() {
	m.release()
	_ = m.conn.Close()
}

func (m *Monitor) failure(err error) error {
	if m.ctx.Err() != nil {
		return m.ctx.Err()
	}
	return fmt.Errorf("virtual machine monitor: %w", err)
}

func (m *Monitor) Execute(command string, arguments any) (json.RawMessage, error) {
	request := map[string]any{"execute": command}
	if arguments != nil {
		request["arguments"] = arguments
	}
	if err := json.NewEncoder(m.conn).Encode(request); err != nil {
		return nil, m.failure(err)
	}
	for {
		var reply struct {
			Event  string          `json:"event"`
			Return json.RawMessage `json:"return"`
			Error  *struct {
				Description string `json:"desc"`
			} `json:"error"`
		}
		if err := m.decoder.Decode(&reply); err != nil {
			return nil, m.failure(err)
		}
		if reply.Error != nil {
			return nil, fmt.Errorf("%s: %s", command, reply.Error.Description)
		}
		if reply.Event == "" {
			return reply.Return, nil
		}
	}
}

func (m *Monitor) Human(line string) (string, error) {
	raw, err := m.Execute("human-monitor-command", map[string]any{"command-line": line})
	if err != nil {
		return "", err
	}
	var output string
	err = json.Unmarshal(raw, &output)
	return strings.ReplaceAll(output, "\r\n", "\n"), err
}

func (m *Monitor) Shutdown(command string) error {
	data, err := os.ReadFile(filepath.Join(m.dir, "pid"))
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return err
	}
	exited, release, err := watchExit(pid)
	if err != nil {
		return err
	}
	defer release()
	if _, err := m.Execute(command, nil); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, io.MultiReader(m.decoder.Buffered(), m.conn)); err != nil && m.ctx.Err() == nil && !errors.Is(err, syscall.ECONNRESET) {
		return m.failure(err)
	}
	if m.ctx.Err() != nil {
		return m.ctx.Err()
	}
	return exited(m.ctx)
}
