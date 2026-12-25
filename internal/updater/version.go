package updater

import (
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/versionkey"
)

func parseReleaseKey(tag string) []int {
	tag = strings.TrimSpace(tag)
	if key := nightlyKey(tag); key != nil {
		return key
	}
	tag = strings.TrimPrefix(tag, "v")
	if tag == "" {
		return nil
	}
	var key []int
	for _, p := range strings.Split(tag, ".") {
		n, rest := parseLeadingDigits(p)
		if n < 0 {
			continue
		}
		key = append(key, n)
		if rest != "" {
			key = append(key, int(rest[0]))
		}
	}
	return key
}

func parseLeadingDigits(s string) (int, string) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return -1, s
	}
	n, _ := strconv.Atoi(s[:i])
	return n, s[i:]
}

// IsDevelopmentVersion reports whether current identifies a local/development
// build rather than a published release. The updater compares a development
// build's commit with the latest release before deciding whether it is stale.
func IsDevelopmentVersion(current string) bool {
	current = strings.TrimSpace(current)
	if current == "" || current == "dev" || strings.HasPrefix(current, "dev-") || strings.HasSuffix(current, "-dev") || strings.Contains(current, "-dev-") {
		return true
	}
	return isGoPseudoVersion(current)
}

func isGoPseudoVersion(v string) bool {
	if strings.HasPrefix(v, "v0.0.0-") {
		return true
	}
	dash := strings.IndexByte(v, '-')
	if dash <= 0 || !strings.HasPrefix(v[dash+1:], "0.") {
		return false
	}
	return strings.Contains(v[dash+1:], "-")
}

func IsNewerRelease(latestTag, current string) bool {
	latest := parseReleaseKey(latestTag)
	if len(latest) == 0 {
		return false
	}
	current = strings.TrimSpace(current)
	if IsDevelopmentVersion(current) {
		return true
	}
	cur := parseReleaseKey(current)
	if len(cur) == 0 {
		return true
	}
	return versionkey.Compare(latest, cur) > 0
}
