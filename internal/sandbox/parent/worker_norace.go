//go:build !race

package parent

func raceEnabled() bool { return false }
