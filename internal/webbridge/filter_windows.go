package webbridge

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
	"golang.org/x/sys/windows"
)

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

func applyWFP(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	if DirectApproved(ctx) {
		return func() {}, nil
	}
	token, sid, err := commandToken()
	if err != nil {
		return nil, fmt.Errorf("create managed command token: %w", err)
	}
	release, err := wfp.Apply(sid)
	if err != nil {
		_ = token.Close()
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Token = syscall.Token(token)
	return func() { release(); _ = token.Close() }, nil
}

func commandToken() (windows.Token, string, error) {
	var current windows.Token
	access := uint32(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ASSIGN_PRIMARY | windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ADJUST_SESSIONID)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), access, &current); err != nil {
		return 0, "", err
	}
	defer current.Close()
	user, err := current.GetTokenUser()
	if err != nil {
		return 0, "", err
	}
	groups, err := current.GetTokenGroups()
	if err != nil {
		return 0, "", err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, "", err
	}
	identity := fmt.Sprintf("S-1-9-%d-%d-%d-%d", binary.LittleEndian.Uint32(random[0:]), binary.LittleEndian.Uint32(random[4:]), binary.LittleEndian.Uint32(random[8:]), binary.LittleEndian.Uint32(random[12:]))
	unique, err := windows.StringToSid(identity)
	if err != nil {
		return 0, "", err
	}
	restricting := []windows.SIDAndAttributes{{Sid: user.User.Sid}, {Sid: unique}}
	for _, group := range groups.AllGroups() {
		if group.Attributes&windows.SE_GROUP_ENABLED != 0 && group.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY == 0 {
			restricting = append(restricting, windows.SIDAndAttributes{Sid: group.Sid})
		}
	}
	var restricted windows.Token
	ok, _, callErr := procCreateRestrictedToken.Call(uintptr(current), 0, 0, 0, 0, 0, uintptr(len(restricting)), uintptr(unsafe.Pointer(&restricting[0])), uintptr(unsafe.Pointer(&restricted)))
	if ok == 0 {
		return 0, "", callErr
	}
	return restricted, identity, nil
}
