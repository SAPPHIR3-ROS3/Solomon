package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

var nightlyVersion = regexp.MustCompile(`^nightly-([0-9]{4})-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)

var releaseListAPI = "https://api.github.com/repos/SAPPHIR3-ROS3/Solomon/releases"

func SetReleaseListAPIURL(url string) func() {
	previous := releaseListAPI
	releaseListAPI = url
	return func() { releaseListAPI = previous }
}

func IsNightlyTag(tag string) bool { return nightlyVersion.MatchString(tag) }

func nightlyKey(tag string) []int {
	match := nightlyVersion.FindStringSubmatch(tag)
	if match == nil {
		return nil
	}
	year, _ := strconv.Atoi(match[1])
	month, _ := strconv.Atoi(match[2])
	day, _ := strconv.Atoi(match[3])
	return []int{year, month*100 + day, -1}
}

func channelReleaseTag(ctx context.Context) (string, error) {
	if config.ReadUpdateSettings().Channel != config.UpdateChannelNightly {
		return latestStableTag(ctx)
	}
	releases, err := publishedReleases(ctx)
	if err != nil {
		return "", err
	}
	newest := ""
	for _, release := range releases {
		if newest == "" || IsNewerRelease(release.TagName, newest) {
			newest = release.TagName
		}
	}
	if newest == "" {
		return latestStableTag(ctx)
	}
	return newest, nil
}

func latestNightlyTag(ctx context.Context) (string, error) {
	releases, err := publishedReleases(ctx)
	if err != nil {
		return "", err
	}
	newest := ""
	for _, release := range releases {
		if IsNightlyTag(release.TagName) && (newest == "" || IsNewerRelease(release.TagName, newest)) {
			newest = release.TagName
		}
	}
	if newest == "" {
		return "", fmt.Errorf("no nightly release is published")
	}
	return newest, nil
}

func publishedReleases(ctx context.Context) ([]releaseJSON, error) {
	body, err := fetchReleaseAPI(ctx, releaseListAPI+"?per_page=10")
	if err != nil {
		return nil, err
	}
	var listed []releaseJSON
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}
	published := listed[:0]
	for _, release := range listed {
		stable := !release.Prerelease && releaseBase(release.TagName) == release.TagName && release.TagName != ""
		if !release.Draft && (stable || IsNightlyTag(release.TagName)) {
			published = append(published, release)
		}
	}
	return published, nil
}

func latestStableTag(ctx context.Context) (string, error) {
	body, err := fetchReleaseAPI(ctx, latestReleaseAPI)
	if err != nil {
		return "", err
	}
	var release releaseJSON
	if err := json.Unmarshal(body, &release); err != nil {
		return "", err
	}
	tag := strings.TrimSpace(release.TagName)
	if tag == "" {
		return "", fmt.Errorf("empty release tag from %s/%s", githubOwner, githubRepo)
	}
	return tag, nil
}

func fetchReleaseAPI(ctx context.Context, url string) ([]byte, error) {
	if err := githubAPIGate(); err != nil {
		return nil, err
	}
	resp, err := httpGetLatest(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := observeRateLimit(resp); err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases API: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
