package isolation

import (
	"os"
	"path/filepath"
)

// windowsPythonSiteCustomize keeps Python's private directories usable in the
// sandbox. Since 3.12.4 (CVE-2024-4030) os.mkdir(mode=0o700), which tempfile
// uses for every temporary directory, sets a protected DACL for SYSTEM,
// Administrators and OWNER RIGHTS. The AppContainer half of the access check
// matches none of them, so the process cannot use the directory it just
// created and pip, pytest and similar tools fail with PermissionError. In the
// sandbox the parent is already private to the command (its scratch or
// workspace), so the directory inherits that ACL instead. Any other
// sitecustomize on the path still runs.
const windowsPythonSiteCustomize = `import os as _os
import sys as _sys

if _os.name == "nt":
    _solomon_mkdir = _os.mkdir

    def _mkdir(path, mode=0o777, *, dir_fd=None):
        if mode == 0o700:
            mode = 0o777
        return _solomon_mkdir(path, mode, dir_fd=dir_fd)

    _os.mkdir = _mkdir

_here = _os.path.dirname(_os.path.abspath(__file__))
_saved = list(_sys.path)
_self = _sys.modules.pop("sitecustomize", None)
_sys.path[:] = [p for p in _sys.path if _os.path.abspath(p or ".") != _here]
try:
    import sitecustomize  # noqa: F401  the user's own, if any
except ImportError:
    pass
finally:
    _sys.path[:] = _saved
    if _self is not None:
        _sys.modules["sitecustomize"] = _self
`

// windowsPythonShim writes the sandbox sitecustomize into the command's
// scratch directory and returns the directory for PYTHONPATH.
func windowsPythonShim(scratch string) (string, error) {
	dir := filepath.Join(scratch, "solomon-python")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, "sitecustomize.py"), []byte(windowsPythonSiteCustomize), 0o600)
}
