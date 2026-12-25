package replcomplete

import "os/exec"

var goSubcommands = []string{
	"bug", "build", "clean", "doc", "env", "fix", "fmt", "generate", "get", "help", "install", "list",
	"mod", "run", "telemetry", "test", "tool", "version", "vet", "work",
}

func goSubcommandCandidates() []string {
	if _, err := exec.LookPath("go"); err != nil {
		return nil
	}
	return goSubcommands
}
