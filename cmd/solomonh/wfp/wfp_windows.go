//go:build windows

// Package wfp blocks direct outbound traffic of sandboxed commands with the
// Windows Filtering Platform. The service runs in the elevated helper
// (solomonh wfp-service); Solomon asks it over a named pipe.
package wfp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wfpPipeName         = `\\.\pipe\solomon-wfp`
	fwpmSessionDynamic  = 0x00000001
	rpcCAuthnWinNT      = 10
	fwpActionBlock      = 0x00001001
	fwpActionPermit     = 0x00001002
	fwpMatchEqual       = 0
	fwpDataTypeByteBlob = 9
	fwpDataTypeUint32   = 3
)

var (
	modFwpuclnt           = windows.NewLazySystemDLL("fwpuclnt.dll")
	procFwpmEngineOpen0   = modFwpuclnt.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0  = modFwpuclnt.NewProc("FwpmEngineClose0")
	procFwpmFilterAdd0    = modFwpuclnt.NewProc("FwpmFilterAdd0")
	procFwpmFilterDelete0 = modFwpuclnt.NewProc("FwpmFilterDeleteById0")
	procFwpmGetAppId      = modFwpuclnt.NewProc("FwpmGetAppIdFromFileName0")
	procFwpmFreeMemory0   = modFwpuclnt.NewProc("FwpmFreeMemory0")

	fwpmLayerALEAuthConnectV4 = windows.GUID{Data1: 0xc38d57d1, Data2: 0x05a7, Data3: 0x4c33, Data4: [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}}
	fwpmConditionALEAppID     = windows.GUID{Data1: 0xd78e1e87, Data2: 0x8644, Data3: 0x4ea5, Data4: [8]byte{0x94, 0x37, 0xd8, 0x09, 0xec, 0xef, 0xc9, 0x71}}
	fwpmConditionIPRemoteAddr = windows.GUID{Data1: 0xb235ae9a, Data2: 0x1d64, Data3: 0x49b8, Data4: [8]byte{0xa4, 0x4c, 0x5f, 0xf3, 0xd9, 0x09, 0x50, 0x45}}
)

type fwpmDisplayData0 struct {
	name        *uint16
	description *uint16
}

type fwpmSession0 struct {
	sessionKey           windows.GUID
	displayData          fwpmDisplayData0
	flags                uint32
	txnWaitTimeoutInMSec uint32
	processId            uint32
	sid                  uintptr
	username             *uint16
	kernelMode           int32
}

type fwpByteBlob struct {
	size uint32
	data *byte
}

type fwpConditionValue0 struct {
	dataType uint32
	_        uint32
	value    uintptr
}

type fwpmFilterCondition0 struct {
	fieldKey       windows.GUID
	matchType      uint32
	_              uint32
	conditionValue fwpConditionValue0
}

type fwpmAction0 struct {
	actionType uint32
	filterType windows.GUID
}

type fwpValue0 struct {
	dataType uint32
	_        uint32
	value    uintptr
}

type fwpmFilter0 struct {
	filterKey           windows.GUID
	displayData         fwpmDisplayData0
	flags               uint32
	providerKey         *windows.GUID
	providerData        fwpByteBlob
	layerKey            windows.GUID
	subLayerKey         windows.GUID
	weight              fwpValue0
	numFilterConditions uint32
	_                   uint32
	filterCondition     *fwpmFilterCondition0
	action              fwpmAction0
	rawContext          uint64
	reserved            *windows.GUID
	filterId            uint64
	effectiveWeight     fwpValue0
}

type wfpRequest struct {
	Action string `json:"action"`
	App    string `json:"app,omitempty"`
	ID     uint64 `json:"id,omitempty"`
}

type wfpResponse struct {
	OK    bool   `json:"ok"`
	ID    uint64 `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

type wfpEngine struct {
	mu     sync.Mutex
	handle uintptr
}

func openWFPEngine() (*wfpEngine, error) {
	name, _ := windows.UTF16PtrFromString("Solomon WFP Session")
	session := fwpmSession0{
		displayData: fwpmDisplayData0{name: name},
		flags:       fwpmSessionDynamic,
	}
	var handle uintptr
	r1, _, _ := procFwpmEngineOpen0.Call(0, rpcCAuthnWinNT, 0, uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(&handle)))
	if r1 != 0 {
		return nil, fmt.Errorf("FwpmEngineOpen0 failed: 0x%x", r1)
	}
	return &wfpEngine{handle: handle}, nil
}

func (e *wfpEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle != 0 {
		_, _, _ = procFwpmEngineClose0.Call(e.handle)
		e.handle = 0
	}
}

func (e *wfpEngine) BlockAppDirectOutbound(appPath string) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return 0, fmt.Errorf("WFP engine closed")
	}
	appUTF16, err := windows.UTF16PtrFromString(appPath)
	if err != nil {
		return 0, err
	}
	var appBlob *fwpByteBlob
	r1, _, _ := procFwpmGetAppId.Call(uintptr(unsafe.Pointer(appUTF16)), uintptr(unsafe.Pointer(&appBlob)))
	if r1 != 0 || appBlob == nil {
		return 0, fmt.Errorf("FwpmGetAppIdFromFileName0 failed: 0x%x", r1)
	}
	defer procFwpmFreeMemory0.Call(uintptr(unsafe.Pointer(&appBlob)))

	name, _ := windows.UTF16PtrFromString("Solomon Block Direct Outbound")
	cond := fwpmFilterCondition0{
		fieldKey:       fwpmConditionALEAppID,
		matchType:      fwpMatchEqual,
		conditionValue: fwpConditionValue0{dataType: fwpDataTypeByteBlob, value: uintptr(unsafe.Pointer(appBlob))},
	}
	filter := fwpmFilter0{
		displayData:         fwpmDisplayData0{name: name},
		layerKey:            fwpmLayerALEAuthConnectV4,
		weight:              fwpValue0{dataType: fwpDataTypeUint32, value: 1},
		numFilterConditions: 1,
		filterCondition:     &cond,
		action:              fwpmAction0{actionType: fwpActionBlock},
	}
	var id uint64
	r1, _, _ = procFwpmFilterAdd0.Call(e.handle, uintptr(unsafe.Pointer(&filter)), 0, uintptr(unsafe.Pointer(&id)))
	if r1 != 0 {
		return 0, fmt.Errorf("FwpmFilterAdd0 failed: 0x%x", r1)
	}
	return id, nil
}

func (e *wfpEngine) RemoveFilter(id uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || id == 0 {
		return nil
	}
	r1, _, _ := procFwpmFilterDelete0.Call(e.handle, uintptr(id))
	if r1 != 0 {
		return fmt.Errorf("FwpmFilterDeleteById0 failed: 0x%x", r1)
	}
	return nil
}

// RunService serves filter requests until ctx ends.
func RunService(ctx context.Context) error {
	engine, err := openWFPEngine()
	if err != nil {
		return err
	}
	defer engine.Close()

	pipeUTF16, err := windows.UTF16PtrFromString(wfpPipeName)
	if err != nil {
		return err
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		h, err := windows.CreateNamedPipe(
			pipeUTF16,
			windows.PIPE_ACCESS_DUPLEX,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT,
			windows.PIPE_UNLIMITED_INSTANCES,
			4096, 4096, 0, nil,
		)
		if err != nil {
			return err
		}
		if err := windows.ConnectNamedPipe(h, nil); err != nil && err != windows.ERROR_PIPE_CONNECTED {
			_ = windows.CloseHandle(h)
			continue
		}
		go handleWFPPipe(h, engine)
	}
}

func handleWFPPipe(h windows.Handle, engine *wfpEngine) {
	defer windows.CloseHandle(h)
	f := newPipeConn(h)
	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		return
	}
	var req wfpRequest
	var resp wfpResponse
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		resp = wfpResponse{Error: err.Error()}
	} else {
		switch req.Action {
		case "apply":
			id, err := engine.BlockAppDirectOutbound(req.App)
			if err != nil {
				resp = wfpResponse{Error: err.Error()}
			} else {
				resp = wfpResponse{OK: true, ID: id}
			}
		case "remove":
			if err := engine.RemoveFilter(req.ID); err != nil {
				resp = wfpResponse{Error: err.Error()}
			} else {
				resp = wfpResponse{OK: true}
			}
		default:
			resp = wfpResponse{Error: "unknown action"}
		}
	}
	data, _ := json.Marshal(resp)
	_, _ = f.Write(append(data, '\n'))
}

type pipeConn struct {
	h windows.Handle
}

func newPipeConn(h windows.Handle) *pipeConn { return &pipeConn{h: h} }

func (p *pipeConn) Read(b []byte) (int, error) {
	var n uint32
	if err := windows.ReadFile(p.h, b, &n, nil); err != nil {
		return int(n), err
	}
	return int(n), nil
}

func (p *pipeConn) Write(b []byte) (int, error) {
	var n uint32
	if err := windows.WriteFile(p.h, b, &n, nil); err != nil {
		return int(n), err
	}
	return int(n), nil
}

func sendWFPRequest(req wfpRequest) (wfpResponse, error) {
	pipeUTF16, err := windows.UTF16PtrFromString(wfpPipeName)
	if err != nil {
		return wfpResponse{}, err
	}
	h, err := windows.CreateFile(pipeUTF16, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return wfpResponse{}, err
	}
	defer windows.CloseHandle(h)
	conn := newPipeConn(h)
	data, _ := json.Marshal(req)
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return wfpResponse{}, err
	}
	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return wfpResponse{}, fmt.Errorf("empty WFP service response")
	}
	var resp wfpResponse
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return wfpResponse{}, err
	}
	return resp, nil
}

// Apply asks the service to block direct outbound traffic of cmd's executable
// and returns the function that removes the filter. Without the service it
// does nothing.
func Apply(cmd *exec.Cmd) (func(), error) {
	if cmd == nil || strings.TrimSpace(cmd.Path) == "" {
		return func() {}, nil
	}
	_ = net.IPv4(127, 0, 0, 1)
	resp, err := sendWFPRequest(wfpRequest{Action: "apply", App: cmd.Path})
	if err != nil || !resp.OK {
		return func() {}, nil
	}
	id := resp.ID
	return func() {
		_, _ = sendWFPRequest(wfpRequest{Action: "remove", ID: id})
	}, nil
}
