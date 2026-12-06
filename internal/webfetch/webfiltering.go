package webfetch

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"

func DomainBlockedForTest(host string, rules []string) (bool, string) {
	return webaccess.DomainBlocked(host, rules)
}

func ClassifyHTTPStatusForTest(status int, body []byte) string {
	return classifyHTTPStatus(status, body)
}

func RetryableFetchErrorForTest(err error) bool {
	return retryableFetchError(err)
}

func ResetSharedClientForTest() {
	clientMu.Lock()
	defer clientMu.Unlock()
	sharedClient = nil
	maxRedirects = 0
}
