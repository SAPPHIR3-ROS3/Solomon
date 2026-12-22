//go:build !darwin && !windows

package systemlanguage

func preferredTags() []string {
	return FromEnvironment()
}
