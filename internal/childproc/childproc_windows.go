package childproc

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// TokenEnv names the inherited handle of the ordinary token.
const TokenEnv = "SOLOMON_CHILD_TOKEN"

// TokenAccess is the access that handle carries: enough to start processes and
// to derive the sandbox tokens.
const TokenAccess = windows.TOKEN_ASSIGN_PRIMARY | windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ADJUST_SESSIONID

var childToken = takeToken()

// takeToken claims the handle before any child can start, so children see
// neither the variable nor the handle.
func takeToken() windows.Token {
	value, ok := os.LookupEnv(TokenEnv)
	if !ok {
		return 0
	}
	_ = os.Unsetenv(TokenEnv)
	handle, err := strconv.ParseUint(value, 10, 64)
	if err != nil || handle == 0 {
		return 0
	}
	token := windows.Token(handle)
	own, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return 0
	}
	user, err := token.GetTokenUser()
	if err != nil || !user.User.Sid.Equals(own.User.Sid) {
		return 0
	}
	if err := windows.SetHandleInformation(windows.Handle(token), windows.HANDLE_FLAG_INHERIT, 0); err != nil {
		return 0
	}
	return token
}

func prepare(cmd *exec.Cmd) *exec.Cmd {
	if childToken != 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(childToken)}
		// With a token and no environment, os/exec would build the
		// environment of a new logon instead of passing on this one.
		cmd.Env = os.Environ()
	}
	return cmd
}

// SetAttributes replaces the attributes of cmd but keeps its token.
func SetAttributes(cmd *exec.Cmd, attributes syscall.SysProcAttr) {
	if cmd.SysProcAttr != nil && attributes.Token == 0 {
		attributes.Token = cmd.SysProcAttr.Token
	}
	cmd.SysProcAttr = &attributes
}

// OpenToken returns the ordinary token of this process, from which tokens for
// children are derived. The one of a hardened daemon has a raised level.
func OpenToken(access uint32) (windows.Token, error) {
	process := windows.CurrentProcess()
	if childToken == 0 {
		var token windows.Token
		err := windows.OpenProcessToken(process, access, &token)
		return token, err
	}
	var handle windows.Handle
	if err := windows.DuplicateHandle(process, windows.Handle(childToken), process, &handle, access, false, 0); err != nil {
		return 0, fmt.Errorf("copy the token for child processes: %w", err)
	}
	return windows.Token(handle), nil
}

// LowerToken gives token, derived from the token of this process, the level of
// an ordinary child. A restricted token must be derived that way: Windows starts
// a process with one only when it comes from the caller's own token.
func LowerToken(token windows.Token) error {
	if childToken == 0 {
		return nil
	}
	var buffer [64]byte
	var size uint32
	if err := windows.GetTokenInformation(childToken, windows.TokenIntegrityLevel, &buffer[0], uint32(len(buffer)), &size); err != nil {
		return err
	}
	return windows.SetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], size)
}

// CreateProcess is windows.CreateProcess for a child with the ordinary token.
func CreateProcess(application, commandLine *uint16, inherit bool, flags uint32, env, dir *uint16, startup *windows.StartupInfo, info *windows.ProcessInformation) error {
	if childToken == 0 {
		return windows.CreateProcess(application, commandLine, nil, nil, inherit, flags, env, dir, startup, info)
	}
	return windows.CreateProcessAsUser(childToken, application, commandLine, nil, nil, inherit, flags, env, dir, startup, info)
}
