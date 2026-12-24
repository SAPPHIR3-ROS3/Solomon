//go:build !windows

package isolation

func administratorRepositories(string) []string { return nil }
