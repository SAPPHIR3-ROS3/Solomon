//go:build windows

package wfp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

const (
	serviceName      = "SolomonWFP"
	defaultPipe      = `\\.\pipe\solomon-wfp`
	pipeSDDL         = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;AU)"
	pipeRejectRemote = 0x00000008
)

// ExemptGroups are the token groups that keep a process of a managed user on
// the network. Managed commands run with these groups converted to deny-only,
// so they fall through to the user's deny entry while every other process of
// that user keeps direct access. The token is deliberately not restricted:
// Schannel refuses credentials to tokens that carry restricting SIDs.
var ExemptGroups = []string{"S-1-5-15", "S-1-2-0"}

func pipeName() string {
	if name := os.Getenv("SOLOMON_WFP_PIPE"); strings.HasPrefix(name, defaultPipe+"-") {
		return name
	}
	return defaultPipe
}

type request struct {
	Action string `json:"action"`
	SID    string `json:"sid,omitempty"`
	ID     uint64 `json:"id,omitempty"`
}

type response struct {
	OK    bool   `json:"ok"`
	ID    uint64 `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

type guard struct {
	mu      sync.Mutex
	engine  *engine
	next    uint64
	active  map[uint64]string
	permits []uint64
	blocks  []uint64
}

func (g *guard) apply(sid, client string) (uint64, error) {
	parsed, err := windows.StringToSid(sid)
	if err != nil {
		return 0, err
	}
	if !strings.EqualFold(parsed.String(), client) {
		return 0, fmt.Errorf("the command identity %s does not match the caller %s", sid, client)
	}
	sid = parsed.String()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.next++
	id := g.next
	g.active[id] = sid
	if err := g.rebuild(); err != nil {
		delete(g.active, id)
		_ = g.rebuild()
		return 0, err
	}
	return id, nil
}

func (g *guard) release(id uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.active[id]; !ok {
		return nil
	}
	delete(g.active, id)
	return g.rebuild()
}

func (g *guard) rebuild() error {
	if len(g.active) == 0 {
		g.engine.remove(g.blocks)
		g.engine.remove(g.permits)
		g.blocks, g.permits = nil, nil
		return nil
	}
	seen := map[string]bool{}
	sids := make([]string, 0, len(g.active))
	for _, sid := range g.active {
		if !seen[sid] {
			seen[sid] = true
			sids = append(sids, sid)
		}
	}
	permits, err := g.engine.addPermits(sids)
	if err != nil {
		return err
	}
	g.engine.remove(g.permits)
	g.permits = permits
	if len(g.blocks) == 0 {
		blocks, err := g.engine.addBlocks()
		if err != nil {
			return err
		}
		g.blocks = blocks
	}
	return nil
}

func RunService(ctx context.Context) error {
	service, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !service {
		return serveAll(ctx)
	}
	return svc.Run(serviceName, handler{})
}

type handler struct{}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveAll(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-done:
			cancel()
			if err != nil {
				return true, 1
			}
			return false, 0
		case change := <-requests:
			switch change.Cmd {
			case svc.Interrogate:
				status <- change.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				return false, 0
			}
		}
	}
}

// serveAll runs the network filter and the secrets vault in the service
// process. A vault failure is logged and does not stop the filter. A filter on
// a pipe of its own is a test: the vault belongs to the installed service.
func serveAll(ctx context.Context) error {
	if pipeName() != defaultPipe {
		return serve(ctx)
	}
	go func() {
		executable, err := os.Executable()
		if err == nil {
			var launcher *vaultsvc.Launcher
			launcher, err = vaultsvc.NewLauncher(agentpermissions.IsLocalTestHelper(executable))
			if err == nil {
				err = vaultsvc.Serve(ctx, vaultsvc.NewService(), launcher)
			}
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("vault service stopped: %v", err)
		}
	}()
	return serve(ctx)
}

func serve(ctx context.Context) error {
	current, err := openEngine()
	if err != nil {
		return err
	}
	defer current.close()
	state := &guard{engine: current, active: map[uint64]string{}}
	descriptor, err := windows.SecurityDescriptorFromString(pipeSDDL)
	if err != nil {
		return err
	}
	attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	name, err := windows.UTF16PtrFromString(pipeName())
	if err != nil {
		return err
	}
	mode := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_FIRST_PIPE_INSTANCE)
	for ctx.Err() == nil {
		h, err := windows.CreateNamedPipe(name, mode, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|pipeRejectRemote, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, attributes)
		if err != nil {
			return err
		}
		mode = windows.PIPE_ACCESS_DUPLEX
		stop := context.AfterFunc(ctx, func() { _ = windows.CloseHandle(h) })
		err = windows.ConnectNamedPipe(h, nil)
		stopped := !stop()
		if stopped {
			return ctx.Err()
		}
		if err != nil && err != windows.ERROR_PIPE_CONNECTED {
			_ = windows.CloseHandle(h)
			continue
		}
		go handle(h, state)
	}
	return ctx.Err()
}

func handle(h windows.Handle, state *guard) {
	defer windows.CloseHandle(h)
	conn := &pipeConn{h: h}
	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}
	var req request
	result := response{OK: true}
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		result = response{Error: err.Error()}
	} else {
		switch req.Action {
		case "apply":
			client, err := pipeClientUser(h)
			var id uint64
			if err == nil {
				id, err = state.apply(req.SID, client)
			}
			result = response{OK: err == nil, ID: id}
			if err != nil {
				result.Error = err.Error()
			}
		case "remove":
			if err := state.release(req.ID); err != nil {
				result = response{Error: err.Error()}
			}
		default:
			result = response{Error: "unknown action"}
		}
	}
	data, _ := json.Marshal(result)
	_, _ = conn.Write(append(data, '\n'))
}

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

// pipeClientUser returns the user SID of the process on the other end of the pipe.
func pipeClientUser(h windows.Handle) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := procImpersonateNamedPipeClient.Call(uintptr(h)); ok == 0 {
		return "", fmt.Errorf("identify WFP client: %w", err)
	}
	var token windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if revertErr := windows.RevertToSelf(); revertErr != nil {
		panic(revertErr)
	}
	if err != nil {
		return "", fmt.Errorf("identify WFP client: %w", err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("identify WFP client: %w", err)
	}
	return user.User.Sid.String(), nil
}

type pipeConn struct {
	h windows.Handle
}

func (p *pipeConn) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(p.h, b, &n, nil)
	return int(n), err
}

func (p *pipeConn) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(p.h, b, &n, nil)
	return int(n), err
}
