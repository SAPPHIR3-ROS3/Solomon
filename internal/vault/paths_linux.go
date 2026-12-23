package vault

import "os"

// SocketPath is the vault channel; only root can create it there.
const SocketPath = "/run/solomon/vault.sock"

// ServiceManager starts the solomonh service at boot.
type ServiceManager string

const (
	Systemd ServiceManager = "systemd"
	OpenRC  ServiceManager = "OpenRC"
	// Manual: no known service manager runs. Solomon asks an administrator to
	// start the service, or the system runs StartScript at boot.
	Manual ServiceManager = ""
)

// StartScript starts the service as root on systems without a known manager.
const StartScript = "/usr/local/libexec/solomon/start-vault"

// managers lists, for each service manager, a directory that exists only while
// it runs and the file that defines the solomonh service. Manual comes last.
var managers = []struct {
	name                ServiceManager
	running, definition string
}{
	{Systemd, "/run/systemd/system", "/etc/systemd/system/solomonh.service"},
	{OpenRC, "/run/openrc/started", "/etc/init.d/solomonh"},
	{Manual, "/", StartScript},
}

// RunningServiceManager returns the service manager of this system.
func RunningServiceManager() ServiceManager {
	name, _ := runningManager()
	return name
}

func runningManager() (ServiceManager, string) {
	for _, manager := range managers {
		if info, err := os.Stat(manager.running); err == nil && info.IsDir() {
			return manager.name, manager.definition
		}
	}
	return Manual, StartScript
}

// ServiceDefinition is the file that defines the solomonh service for the
// running service manager.
func ServiceDefinition() string {
	_, definition := runningManager()
	return definition
}

// ServiceDefinitions also covers a manager that was switched on or off after
// the installation, as WSL allows.
func ServiceDefinitions() []string {
	paths := []string{}
	for _, manager := range managers {
		paths = append(paths, manager.definition)
	}
	return paths
}
