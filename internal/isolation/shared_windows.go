package isolation

import (
	"context"
	"os"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

type sharedBatchKey struct{}

type sharedWindowsSandbox struct {
	batch   *windowsShellBatch
	servers int
}

var sharedSandboxes = struct {
	sync.Mutex
	byChat map[string]*sharedWindowsSandbox
}{byChat: map[string]*sharedWindowsSandbox{}}

func ServeInChatSandbox(ctx context.Context, chat string) (context.Context, func()) {
	sharedSandboxes.Lock()
	defer sharedSandboxes.Unlock()
	sandbox := sharedSandboxes.byChat[chat]
	if sandbox == nil {
		sandbox = &sharedWindowsSandbox{batch: &windowsShellBatch{shared: true}}
		sharedSandboxes.byChat[chat] = sandbox
	}
	sandbox.servers++
	return context.WithValue(ctx, sharedBatchKey{}, sandbox.batch), sync.OnceFunc(func() {
		sharedSandboxes.Lock()
		defer sharedSandboxes.Unlock()
		if sandbox.servers--; sandbox.servers == 0 {
			delete(sharedSandboxes.byChat, chat)
			sandbox.batch.retire()
		}
	})
}

func JoinChatSandbox(ctx context.Context, chat string) context.Context {
	sharedSandboxes.Lock()
	defer sharedSandboxes.Unlock()
	if sandbox := sharedSandboxes.byChat[chat]; sandbox != nil {
		return context.WithValue(ctx, sharedBatchKey{}, sandbox.batch)
	}
	return ctx
}

func sharedWindowsBatch(ctx context.Context, policy usage.Policy) *windowsShellBatch {
	batch, _ := ctx.Value(sharedBatchKey{}).(*windowsShellBatch)
	if batch == nil {
		return nil
	}
	_, identities, err := windowsBatchRoots(policy)
	if err != nil {
		return nil
	}
	batch.mu.Lock()
	defer batch.mu.Unlock()
	if batch.closed || batch.profile != nil && !sameWindowsRoots(batch.roots, identities) {
		return nil
	}
	return batch
}

func sameWindowsRoots(a, b []os.FileInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !os.SameFile(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (b *windowsShellBatch) leave() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.users--
	b.closeUnused()
}

func (b *windowsShellBatch) retire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.closeUnused()
}

func (b *windowsShellBatch) closeUnused() {
	if b.closed && b.users == 0 && b.profile != nil {
		b.profile.close()
		b.profile = nil
	}
}
