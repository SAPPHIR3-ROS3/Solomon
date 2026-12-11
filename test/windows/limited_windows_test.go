package windows_test

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsRestrictedUser(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("process already uses a non-elevated token")
	}
	token, err := limitedToken()
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	admin, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		t.Fatal(err)
	}
	restricted := false
	for _, group := range groups.AllGroups() {
		if windows.EqualSid(group.Sid, admin) {
			restricted = group.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY != 0 && group.Attributes&windows.SE_GROUP_ENABLED == 0
		}
	}
	if !restricted {
		t.Fatal("administrator group remains enabled")
	}
	var size uint32
	_ = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &size)
	if size == 0 {
		t.Fatal("integrity label size unavailable")
	}
	buffer := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], size, &size); err != nil {
		t.Fatal(err)
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buffer[0]))
	if label.Label.Sid.String() != "S-1-16-8192" {
		t.Fatal("token does not have medium integrity")
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pattern := "^(TestUsageWindowsNative|TestWindowsExternalFiles|TestWindowsNetworkAndProcessTree|TestWindowsWebGateway|TestWindowsWebChild|TestWindowsProcessChild|TestWindowsPowerShell|TestWindowsFilesNoneAndAttachments)$"
	cmd := exec.CommandContext(ctx, executable, "-test.run="+pattern, "-test.v", "-test.count=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token), HideWindow: true}
	if trace := os.Getenv("SOLOMON_WINDOWS_SHELL_TRACE"); trace != "" {
		cmd.Env = append(cmd.Environ(), "SOLOMON_WINDOWS_SHELL_TRACE="+trace)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "PASS") {
		t.Fatalf("restricted medium-integrity Windows suite: %v\n%s", err, out)
	}
	t.Logf("restricted medium-integrity Windows suite:\n%s", out)
}

func limitedToken() (windows.Token, error) {
	var source windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &source); err != nil {
		return 0, err
	}
	defer source.Close()
	admin, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return 0, err
	}
	disabled := windows.SIDAndAttributes{Sid: admin}
	var token windows.Token
	ok, _, err := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken").Call(uintptr(source), 1, 1, uintptr(unsafe.Pointer(&disabled)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return 0, err
	}
	medium, err := windows.StringToSid("S-1-16-8192")
	if err != nil {
		token.Close()
		return 0, err
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: medium, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		token.Close()
		return 0, fmt.Errorf("set medium integrity: %w", err)
	}
	user, err := source.GetTokenUser()
	if err != nil {
		token.Close()
		return 0, err
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:(A;;GA;;;" + user.User.Sid.String() + ")(A;;GA;;;SY)")
	if err != nil {
		token.Close()
		return 0, err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		token.Close()
		return 0, err
	}
	defaults := struct{ DACL *windows.ACL }{acl}
	if err := windows.SetTokenInformation(token, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&defaults)), uint32(unsafe.Sizeof(defaults))); err != nil {
		token.Close()
		return 0, err
	}
	owner := struct{ SID *windows.SID }{user.User.Sid}
	if err := windows.SetTokenInformation(token, windows.TokenOwner, (*byte)(unsafe.Pointer(&owner)), uint32(unsafe.Sizeof(owner))); err != nil {
		token.Close()
		return 0, err
	}
	return token, nil
}
