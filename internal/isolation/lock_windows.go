package isolation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// lockPermissions keeps other processes from changing the permissions of path
// until the returned function runs. A change rewrites the whole list, so two at
// once would drop an entry; the null device is shared by every sandbox of the
// computer. A lock that is refused or held too long does not stop the change.
func lockPermissions(path string) func() {
	sum := sha256.Sum256([]byte(strings.ToLower(path)))
	name, err := windows.UTF16PtrFromString(`Global\solomon-permissions-` + hex.EncodeToString(sum[:16]))
	if err != nil {
		return func() {}
	}
	// The mutex belongs to the thread.
	runtime.LockOSThread()
	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) || mutex == 0 {
		runtime.UnlockOSThread()
		return func() {}
	}
	event, err := windows.WaitForSingleObject(mutex, uint32((10 * time.Second).Milliseconds()))
	held := err == nil && (event == windows.WAIT_OBJECT_0 || event == windows.WAIT_ABANDONED)
	return func() {
		if held {
			_ = windows.ReleaseMutex(mutex)
		}
		_ = windows.CloseHandle(mutex)
		runtime.UnlockOSThread()
	}
}
