//go:build !windows

package isolation

// PrepareWorkspace is needed only on Windows, where sandbox access is granted
// through file ACLs.
func PrepareWorkspace(string) error { return nil }

// PrepareTools is needed only on Windows.
func PrepareTools() {}
