package webbridge

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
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

// commandToken returns a copy of Solomon's token whose WFP exemption groups
// are deny-only, plus the user SID the WFP service blocks. The token must not
// carry restricting SIDs: Schannel rejects such callers in
// AcquireCredentialsHandle with SEC_E_NO_CREDENTIALS, which breaks the curl.exe
// and every other Schannel client shipped with Windows.
func commandToken() (windows.Token, string, error) {
	access := uint32(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ASSIGN_PRIMARY | windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ADJUST_SESSIONID)
	var current windows.Token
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
	var disable []windows.SIDAndAttributes
	for _, exempt := range wfp.ExemptGroups {
		sid, err := windows.StringToSid(exempt)
		if err != nil {
			return 0, "", err
		}
		for _, group := range groups.AllGroups() {
			if group.Sid.Equals(sid) && group.Attributes&windows.SE_GROUP_ENABLED != 0 && group.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY == 0 {
				disable = append(disable, windows.SIDAndAttributes{Sid: group.Sid})
			}
		}
	}
	if len(disable) == 0 {
		return 0, "", fmt.Errorf("the Solomon token has none of the WFP exemption groups %v enabled", wfp.ExemptGroups)
	}
	var managed windows.Token
	ok, _, callErr := procCreateRestrictedToken.Call(uintptr(current), 0, uintptr(len(disable)), uintptr(unsafe.Pointer(&disable[0])), 0, 0, 0, 0, uintptr(unsafe.Pointer(&managed)))
	if ok == 0 {
		return 0, "", callErr
	}
	if err := childproc.LowerToken(managed); err != nil {
		_ = managed.Close()
		return 0, "", fmt.Errorf("lower the managed command token: %w", err)
	}
	return managed, user.User.Sid.String(), nil
}

// LogSchannelFailure records the isolation state without saving shell output or arguments.
func LogSchannelFailure(ctx context.Context, cmd *exec.Cmd, output string) {
	if !strings.Contains(output, "AcquireCredentialsHandle") || !strings.Contains(output, "SEC_E_NO_CREDENTIALS") {
		return
	}
	params := map[string]any{
		"error":           "Schannel AcquireCredentialsHandle: SEC_E_NO_CREDENTIALS (0x8009030e)",
		"executable":      filepath.Base(cmd.Path),
		"web_managed":     webaccess.Managed(ctx),
		"direct_approved": DirectApproved(ctx),
	}
	if id := logging.RequestID(ctx); id != "" {
		params["request_id"] = id
	}
	if cmd.ProcessState != nil {
		params["pid"] = cmd.ProcessState.Pid()
		params["exit_code"] = cmd.ProcessState.ExitCode()
	}
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.Token != 0 {
		restricted, err := windows.Token(cmd.SysProcAttr.Token).IsRestricted()
		if err != nil {
			params["token_query_error"] = err.Error()
		} else {
			params["token_restricted"] = restricted
		}
		params["token_source"] = "explicit"
	} else {
		params["token_source"] = "inherited"
	}
	logging.Diagnostic("Windows shell Schannel credential acquisition failed", params)
}
