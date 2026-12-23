//go:build windows

package vaultsvc

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

// tokenIsAppContainer is TOKEN_INFORMATION_CLASS TokenIsAppContainer.
const tokenIsAppContainer = 29

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

// launchClient holds what Launch needs from the calling user, all obtained
// while impersonating it so Windows checks the user's own access.
type launchClient struct {
	token windows.Token
	// ordinary is token as the user has it, for the children of a hardened
	// daemon; protect sets it.
	ordinary   windows.Token
	sid        string
	executable *os.File
	log        windows.Handle
}

func (c *launchClient) close() {
	if c.executable != nil {
		_ = c.executable.Close()
	}
	if c.log != 0 {
		_ = windows.CloseHandle(c.log)
	}
	_ = c.token.Close()
	_ = c.ordinary.Close()
}

// protect raises the token of the daemon and keeps an ordinary one.
func (c *launchClient) protect() error {
	if err := c.keepOrdinary(); err != nil {
		return fmt.Errorf("prepare the token for child processes: %w", err)
	}
	if err := raiseIntegrity(c.token); err != nil {
		return fmt.Errorf("raise the daemon integrity level: %w", err)
	}
	return nil
}

func impersonate(pipe windows.Handle, request *vault.Launch) (*launchClient, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := procImpersonateNamedPipeClient.Call(uintptr(pipe)); ok == 0 {
		return nil, fmt.Errorf("identify the launching process: %w", err)
	}
	client := &launchClient{}
	var thread windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY, true, &thread)
	if err == nil {
		client.executable, err = os.Open(request.Executable)
	}
	if err == nil {
		client.log, err = openLog(request.Log)
	}
	if revert := windows.RevertToSelf(); revert != nil {
		panic(revert)
	}
	if thread != 0 {
		defer thread.Close()
	}
	if err == nil {
		err = client.fromToken(thread)
	}
	if err != nil {
		client.close()
		return nil, err
	}
	return client, nil
}

func (c *launchClient) fromToken(thread windows.Token) error {
	var container uint32
	var size uint32
	if err := windows.GetTokenInformation(thread, tokenIsAppContainer, (*byte)(unsafe.Pointer(&container)), 4, &size); err != nil {
		return err
	}
	if container != 0 {
		return vault.ErrDenied
	}
	level, err := integrityLevel(thread)
	if err != nil {
		return err
	}
	if level < mediumIntegrity {
		return vault.ErrDenied
	}
	user, err := thread.GetTokenUser()
	if err != nil {
		return err
	}
	c.sid = user.User.Sid.String()
	return windows.DuplicateTokenEx(thread, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &c.token)
}

func openLog(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	inherit := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	return windows.CreateFile(name, windows.FILE_APPEND_DATA|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, inherit, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
}

// start creates the daemon in the user's session with the user's token. The
// process and thread objects get access lists, set at creation, that let the
// user wait for, query and stop the daemon but not read or write its memory,
// inject threads, or change those lists (OWNER RIGHTS keeps only READ_CONTROL).
// Threads the daemon creates later are closed by its integrity level; an
// ordinary token travels along for its children (childproc).
func (l *Launcher) start(c *launchClient, image string, request *vault.Launch) (windows.Handle, uint32, error) {
	var processSA, threadSA *windows.SecurityAttributes
	if !l.Unsigned {
		var err error
		if processSA, err = securityAttributes(fmt.Sprintf("D:P(A;;0x1fffff;;;SY)(A;;0x101001;;;%s)(A;;0x20000;;;OW)", c.sid)); err != nil {
			return 0, 0, err
		}
		if threadSA, err = securityAttributes(fmt.Sprintf("D:P(A;;0x1fffff;;;SY)(A;;0x100800;;;%s)(A;;0x20000;;;OW)", c.sid)); err != nil {
			return 0, 0, err
		}
	}
	inherited := []windows.Handle{c.log}
	childToken := ""
	if !l.Unsigned {
		inherited = append(inherited, windows.Handle(c.ordinary))
		childToken = strconv.FormatUint(uint64(c.ordinary), 10)
	}
	command := []string{windows.EscapeArg(image)}
	for _, arg := range request.Args {
		command = append(command, windows.EscapeArg(arg))
	}
	commandLine, err := windows.UTF16PtrFromString(strings.Join(command, " "))
	if err != nil {
		return 0, 0, err
	}
	application, err := windows.UTF16PtrFromString(image)
	if err != nil {
		return 0, 0, err
	}
	// The daemon runs from the protected copy; SOLOMON_BINARY keeps updates
	// and restarts on the user's installed binary unless already set.
	env, err := environmentBlock(slices.Concat([]string{"SOLOMON_BINARY=" + c.executable.Name()}, request.Env, []string{childproc.TokenEnv + "=" + childToken}))
	if err != nil {
		return 0, 0, err
	}
	var dir *uint16
	if request.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(request.Dir); err != nil {
			return 0, 0, err
		}
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, 0, err
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, 0, err
	}
	defer attributes.Delete()
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&inherited[0]), uintptr(len(inherited))*unsafe.Sizeof(inherited[0])); err != nil {
		return 0, 0, err
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Desktop = desktop
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdOutput, startup.StdErr = c.log, c.log
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	if !l.Unsigned {
		flags |= windows.CREATE_SUSPENDED
	}
	var info windows.ProcessInformation
	if err := windows.CreateProcessAsUser(c.token, application, commandLine, processSA, threadSA, true, flags, env, dir, &startup.StartupInfo, &info); err != nil {
		return 0, 0, fmt.Errorf("start the Solomon daemon: %w", err)
	}
	defer windows.CloseHandle(info.Thread)
	if !l.Unsigned {
		err := closeToken(info.Process)
		if err == nil {
			_, err = windows.ResumeThread(info.Thread)
		}
		if err != nil {
			_ = windows.TerminateProcess(info.Process, 1)
			_ = windows.CloseHandle(info.Process)
			return 0, 0, fmt.Errorf("protect the Solomon daemon: %w", err)
		}
	}
	return info.Process, info.ProcessId, nil
}

// keepOrdinary copies token into a handle the daemon inherits.
func (c *launchClient) keepOrdinary() error {
	attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	return windows.DuplicateTokenEx(c.token, childproc.TokenAccess, attributes, windows.SecurityImpersonation, windows.TokenPrimary, &c.ordinary)
}

// daemonIntegrity is "medium plus": above every ordinary process of the user,
// below an elevated one.
const (
	mediumIntegrity = 0x2000
	daemonIntegrity = 0x2100
)

func integrityLevel(token windows.Token) (uint32, error) {
	var buffer [64]byte
	var size uint32
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], uint32(len(buffer)), &size); err != nil {
		return 0, err
	}
	sid := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buffer[0])).Label.Sid
	return sid.SubAuthority(uint32(sid.SubAuthorityCount()) - 1), nil
}

// raiseIntegrity puts the daemon above the other processes of its user. Windows
// labels every process and thread with the level of its token, so those
// processes cannot write to the threads the daemon creates later, whatever
// their access list says.
func raiseIntegrity(token windows.Token) error {
	level, err := integrityLevel(token)
	if err != nil || level >= daemonIntegrity {
		return err
	}
	sid, err := windows.StringToSid(fmt.Sprintf("S-1-16-%d", daemonIntegrity))
	if err != nil {
		return err
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_INTEGRITY}}
	return windows.SetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size())
}

// closeToken hides the token of the new daemon from processes below its level.
// By default they could not change it but could still copy it.
func closeToken(process windows.Handle) error {
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.WRITE_OWNER|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	level, err := integrityLevel(token)
	if err != nil {
		return err
	}
	descriptor, err := windows.SecurityDescriptorFromString(fmt.Sprintf("S:(ML;;NWNRNX;;;S-1-16-%d)", level))
	if err != nil {
		return err
	}
	return windows.SetKernelObjectSecurity(windows.Handle(token), windows.LABEL_SECURITY_INFORMATION, descriptor)
}

func securityAttributes(sddl string) (*windows.SecurityAttributes, error) {
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}, nil
}

func environmentBlock(env []string) (*uint16, error) {
	var block []uint16
	seen := map[string]bool{}
	for index := len(env) - 1; index >= 0; index-- {
		entry := env[index]
		name, _, ok := strings.Cut(entry, "=")
		if !ok || strings.ContainsRune(entry, 0) || seen[strings.ToUpper(name)] {
			continue
		}
		seen[strings.ToUpper(name)] = true
		encoded, err := windows.UTF16FromString(entry)
		if err != nil {
			return nil, err
		}
		block = append(block, encoded...)
	}
	block = append(block, 0)
	return &block[0], nil
}

// authorizeAdministrator grants user a master password change when the pipe
// client is an elevated administrator: the UAC prompt is the proof that the
// person at the keyboard asked for it, which no same-user process can fake.
func authorizeAdministrator(pipe windows.Handle, user string, service *Service) error {
	target, err := windows.StringToSid(user)
	if err != nil {
		return &vault.Error{Code: vault.CodeInvalid, Message: "invalid user"}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, callErr := procImpersonateNamedPipeClient.Call(uintptr(pipe)); ok == 0 {
		return fmt.Errorf("identify the authorizing process: %w", callErr)
	}
	var token windows.Token
	err = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if revert := windows.RevertToSelf(); revert != nil {
		panic(revert)
	}
	if err != nil {
		return err
	}
	defer token.Close()
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	member, err := token.IsMember(administrators)
	if err != nil {
		return err
	}
	if !token.IsElevated() || !member {
		return vault.ErrUnauthorized
	}
	service.Authorize(target.String())
	return nil
}
