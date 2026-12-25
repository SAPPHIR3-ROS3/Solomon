package isolation

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"golang.org/x/sys/windows"
)

type windowsBatchKey struct{}

type windowsShellBatch struct {
	mu      sync.Mutex
	profile *windowsSandboxProfile
	roots   []os.FileInfo
	closed  bool
	shared  bool
	users   int
}

type windowsSandboxProfile struct {
	name         *uint16
	sid          *windows.SID
	capabilities []*windows.SID
	grants       []aclGrant
	closeDesktop func()
}

// BeginShellBatch lazily prepares one Windows AppContainer for shell calls in
// this orchestration. The workspace grants live as long as the batch.
func BeginShellBatch(ctx context.Context) (context.Context, func()) {
	batch := new(windowsShellBatch)
	return context.WithValue(ctx, windowsBatchKey{}, batch), func() {
		batch.mu.Lock()
		defer batch.mu.Unlock()
		batch.closed = true
		if batch.profile != nil {
			batch.profile.close()
			batch.profile = nil
		}
	}
}

func newWindowsSandboxProfile() (*windowsSandboxProfile, error) {
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Solomon.Sandbox.%d.%s", os.Getpid(), rand.Text()))
	if err != nil {
		return nil, err
	}
	profile := &windowsSandboxProfile{name: name}
	result, _, _ := createProfile.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&profile.sid)))
	if int32(result) < 0 {
		return nil, fmt.Errorf("create AppContainer profile: HRESULT 0x%x", result)
	}
	profile.closeDesktop, err = allowServiceDesktop(profile.sid)
	if err != nil {
		profile.close()
		return nil, err
	}
	return profile, nil
}

func (p *windowsSandboxProfile) close() {
	if p.closeDesktop != nil {
		p.closeDesktop()
	}
	revokeWindowsGrants(p.sid, p.grants)
	_, _, _ = deleteProfile.Call(uintptr(unsafe.Pointer(p.name)))
	_ = windows.FreeSid(p.sid)
}

func windowsBatchRoots(policy usage.Policy) ([]string, []os.FileInfo, error) {
	roots, err := windowsShellRoots(policy, nil)
	if err != nil {
		return nil, nil, err
	}
	identities := make([]os.FileInfo, len(roots))
	for i, root := range roots {
		identities[i], err = os.Stat(root)
		if err != nil {
			return nil, nil, err
		}
	}
	return roots, identities, nil
}

func (b *windowsShellBatch) acquire(ctx context.Context, policy usage.Policy) (*windowsSandboxProfile, []string, func(), error) {
	roots, identities, err := windowsBatchRoots(policy)
	if err != nil {
		return nil, nil, nil, err
	}
	b.mu.Lock()
	keep := false
	defer func() {
		if !keep {
			b.mu.Unlock()
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	if b.closed {
		return nil, nil, nil, fmt.Errorf("shell batch is closed")
	}
	if b.profile == nil {
		profile, err := newWindowsSandboxProfile()
		if err != nil {
			return nil, nil, nil, err
		}
		profile.capabilities, err = grantWindowsPaths(ctx, roots, windowsWorkspaceRoot(policy), profile.sid, &profile.grants)
		if err != nil {
			profile.close()
			return nil, nil, nil, err
		}
		b.profile, b.roots = profile, identities
	} else {
		if len(b.roots) != len(identities) {
			return nil, nil, nil, fmt.Errorf("shell batch Files scope changed")
		}
		for i, identity := range identities {
			if !os.SameFile(b.roots[i], identity) {
				return nil, nil, nil, fmt.Errorf("shell batch workspace changed")
			}
		}
	}
	if b.shared {
		b.users++
		return b.profile, roots, b.leave, nil
	}
	keep = true
	return b.profile, roots, b.mu.Unlock, nil
}

// Per-command capabilities prevent later tokens for the same profile from
// inheriting grants to a prior command's extra paths or temporary files.
func newWindowsCommandCapability() (*windows.SID, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	name := "S-1-15-3-1024"
	for i := 0; i < len(random); i += 4 {
		name += fmt.Sprintf("-%d", binary.LittleEndian.Uint32(random[i:]))
	}
	return windows.StringToSid(name)
}
