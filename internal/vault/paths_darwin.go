package vault

// SocketPath is the vault channel; only root can create it there.
const SocketPath = "/private/var/db/solomon/vault.sock"

// ServiceDefinition is the launchd job of solomonh.
func ServiceDefinition() string { return "/Library/LaunchDaemons/org.solomon.solomonh.plist" }

// ServiceDefinitions are the files that may define the service.
func ServiceDefinitions() []string { return []string{ServiceDefinition()} }
