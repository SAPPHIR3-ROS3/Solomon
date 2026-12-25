// Package release updates Solomon and solomonh through the daemon.
package release

const (
	updatePath   = "/__solomon/update"
	helperPath   = "/__solomon/helper-update"
	settingsPath = "/__solomon/gui-settings"
)

const (
	PhaseIdle        = "idle"
	PhaseChecking    = "checking"
	PhaseAvailable   = "available"
	PhaseDownloading = "downloading"
	PhaseReady       = "ready"
	PhaseInstalling  = "installing"
	PhaseRestarting  = "restarting"
)

type Update struct {
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Current    string `json:"current"`
	Latest     string `json:"latest,omitempty"`
	Phase      string `json:"phase"`
	Error      string `json:"error,omitempty"`
	// CheckError answers only the request that asked for the check.
	CheckError string `json:"check_error,omitempty"`
	Notice     string `json:"notice,omitempty"`
	// Helper names the solomonh release installed with this update.
	Helper string `json:"helper,omitempty"`
}

func (u Update) Offered() bool {
	switch u.Phase {
	case PhaseAvailable, PhaseDownloading, PhaseReady, PhaseInstalling, PhaseRestarting:
		return u.Latest != ""
	}
	return false
}

type Helper struct {
	Phase           string `json:"phase"`
	Tag             string `json:"tag,omitempty"`
	Label           string `json:"label,omitempty"`
	CurrentRevision int    `json:"current_revision,omitempty"`
	LatestRevision  int    `json:"latest_revision,omitempty"`
	Downloaded      int64  `json:"downloaded"`
	Total           int64  `json:"total"`
	Automatic       bool   `json:"automatic"`
	AutoInstall     bool   `json:"auto_install,omitempty"`
	Error           string `json:"error,omitempty"`
	CheckError      string `json:"check_error,omitempty"`
	// Staged is the downloaded helper, for the terminal that installs it.
	Staged string `json:"staged,omitempty"`
}

func (h Helper) Offered() bool {
	return h.Phase == PhaseAvailable || h.Phase == PhaseDownloading || h.Phase == PhaseReady
}

type Action struct {
	Action string `json:"action"`
	// Explicit checks also offer the release that replaces a development build.
	Explicit bool `json:"explicit,omitempty"`
	// WithoutHelper installs Solomon only: the terminal took care of solomonh.
	WithoutHelper bool   `json:"without_helper,omitempty"`
	Automatic     bool   `json:"automatic,omitempty"`
	Error         string `json:"error,omitempty"`
}
