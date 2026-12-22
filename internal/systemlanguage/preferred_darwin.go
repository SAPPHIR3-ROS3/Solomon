package systemlanguage

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var appleLanguages = sync.OnceValue(func() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return nil
	}
	return strings.FieldsFunc(string(output), func(r rune) bool {
		return strings.ContainsRune("()\", \t\r\n", r)
	})
})

func preferredTags() []string {
	return append(append([]string{}, appleLanguages()...), FromEnvironment()...)
}
