package tools

import (
	"path/filepath"
	"slices"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
)

type changeOwner struct {
	named  []string
	others []string
}

var changeOwners struct {
	sync.Mutex
	active map[*changeOwner]bool
}

func claimChanges(root string, scope changeScope) *changeOwner {
	owner := &changeOwner{}
	for _, path := range scope.paths {
		if !scope.exact {
			break
		}
		if path = absoluteChange(root, path); !shellscope.Inside(resolvedPath(root), path) {
			owner.named = append(owner.named, path)
		}
	}
	changeOwners.Lock()
	defer changeOwners.Unlock()
	if changeOwners.active == nil {
		changeOwners.active = map[*changeOwner]bool{}
	}
	for other := range changeOwners.active {
		other.others = append(other.others, owner.named...)
		owner.others = append(owner.others, other.named...)
	}
	changeOwners.active[owner] = true
	return owner
}

func (o *changeOwner) release() {
	changeOwners.Lock()
	defer changeOwners.Unlock()
	delete(changeOwners.active, o)
}

func (o *changeOwner) withoutOthers(root string, changes []filechanges.Change, mentioned []string) []filechanges.Change {
	changeOwners.Lock()
	defer changeOwners.Unlock()
	named := map[string]bool{}
	for _, path := range mentioned {
		named[absoluteChange(root, path)] = true
	}
	return slices.DeleteFunc(changes, func(change filechanges.Change) bool {
		path := absoluteChange(root, change.Name)
		return !named[path] && slices.ContainsFunc(o.others, func(other string) bool {
			return shellscope.Inside(path, other)
		})
	})
}

func absoluteChange(root, name string) string {
	name = filepath.FromSlash(name)
	if !filepath.IsAbs(name) {
		name = filepath.Join(root, name)
	}
	return resolvedPath(name)
}

func resolvedPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	if folder, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(folder, filepath.Base(path))
	}
	return filepath.Clean(path)
}
