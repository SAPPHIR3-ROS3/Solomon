package qemu

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	ErrStopped   = errors.New("the virtual machine is not running")
	ErrNoMonitor = errors.New("the virtual machine has no QMP Unix socket to control it; start it with -qmp unix:/path/to/socket,server=on,wait=off, or use action kill to power it off")
	errClosing   = errors.New("the virtual machine closed its monitor because it is exiting")
)

type Monitor struct {
	conn    net.Conn
	decoder *json.Decoder
	release func() bool
	ctx     context.Context
}

func socket(dir string) string { return filepath.Join(dir, "monitor.sock") }

func (v VM) connect(ctx context.Context) (net.Conn, int, error) {
	paths := []string{socket(v.Dir)}
	switch {
	case v.Process != nil:
		paths = v.Process.socketPaths()
	case !v.Created():
		return nil, 0, ErrStopped
	}
	var dialer net.Dialer
	for _, path := range paths {
		conn, err := dialer.DialContext(ctx, "unix", path)
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if err != nil {
			if v.Created() && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ECONNREFUSED) {
				return nil, 0, err
			}
			continue
		}
		pid, err := peerPID(conn)
		if err == nil && (v.Process == nil || pid == v.Process.PID) {
			return conn, pid, nil
		}
		_ = conn.Close()
		if err != nil {
			return nil, 0, err
		}
	}
	if v.Created() || !v.Process.alive() {
		return nil, 0, ErrStopped
	}
	return nil, 0, ErrNoMonitor
}

func (v VM) Dial(ctx context.Context) (*Monitor, error) {
	conn, _, err := v.connect(ctx)
	if err != nil {
		return nil, err
	}
	monitor := &Monitor{conn: conn, decoder: json.NewDecoder(conn), ctx: ctx}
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
	if errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return errClosing
	}
	return fmt.Errorf("virtual machine monitor: %w", err)
}

type message struct {
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Description string `json:"desc"`
	} `json:"error"`
}

func (m *Monitor) send(command string, arguments any) error {
	request := map[string]any{"execute": command}
	if arguments != nil {
		request["arguments"] = arguments
	}
	if err := json.NewEncoder(m.conn).Encode(request); err != nil {
		return m.failure(err)
	}
	return nil
}

func (m *Monitor) receive(command string) (message, error) {
	var reply message
	if err := m.decoder.Decode(&reply); err != nil {
		return reply, m.failure(err)
	}
	if reply.Error != nil {
		return reply, fmt.Errorf("%s: %s", command, reply.Error.Description)
	}
	return reply, nil
}

func (m *Monitor) Execute(command string, arguments any) (json.RawMessage, error) {
	if err := m.send(command, arguments); err != nil {
		return nil, err
	}
	for {
		reply, err := m.receive(command)
		if err != nil || reply.Event == "" {
			return reply.Return, err
		}
	}
}

func (m *Monitor) job(command string, arguments map[string]any) error {
	id := "solomon-" + rand.Text()
	arguments["job-id"] = id
	if err := m.send(command, arguments); err != nil {
		return err
	}
	for accepted, concluded := false, false; !accepted || !concluded; {
		reply, err := m.receive(command)
		if err != nil {
			return err
		}
		accepted = accepted || reply.Event == ""
		if reply.Event != "JOB_STATUS_CHANGE" {
			continue
		}
		var change struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(reply.Data, &change); err != nil {
			return err
		}
		concluded = concluded || change.ID == id && change.Status == "concluded"
	}
	raw, err := m.Execute("query-jobs", nil)
	if err != nil {
		return err
	}
	var jobs []struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &jobs); err != nil {
		return err
	}
	if _, err := m.Execute("job-dismiss", map[string]any{"id": id}); err != nil {
		return err
	}
	for _, job := range jobs {
		if job.ID == id && job.Error != "" {
			return fmt.Errorf("%s: %s", command, job.Error)
		}
	}
	return nil
}

func (m *Monitor) status() (string, error) {
	raw, err := m.Execute("query-status", nil)
	if err != nil {
		return "", err
	}
	var status struct {
		Status string `json:"status"`
	}
	err = json.Unmarshal(raw, &status)
	return status.Status, err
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
