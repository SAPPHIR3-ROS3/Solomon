package webbridge

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

func configureProxyEnv(cmd *exec.Cmd, proxyURL string, ca *proxyCA) {
	env := cmd.Environ()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		env = setEnvVar(env, k, proxyURL)
	}
	for _, k := range []string{"NO_PROXY", "no_proxy"} {
		env = setEnvVar(env, k, "")
	}
	for _, k := range []string{"SSL_CERT_FILE", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "GIT_SSL_CAINFO", "PIP_CERT", "CARGO_HTTP_CAINFO"} {
		env = setEnvVar(env, k, ca.bundlePath)
	}
	for _, k := range []string{"NODE_EXTRA_CA_CERTS", "DENO_CERT"} {
		env = setEnvVar(env, k, ca.certPath)
	}
	if ca.curlHome != "" {
		env = setEnvVar(env, "CURL_HOME", ca.curlHome)
	}
	env = appendGitProxyConfig(env, proxyURL, ca.bundlePath)
	cmd.Env = env
}

func setEnvVar(env []string, key, value string) []string {
	prefix := key + "="
	for i, entry := range env {
		if len(entry) >= len(prefix) && (strings.HasPrefix(entry, prefix) || runtime.GOOS == "windows" && strings.EqualFold(entry[:len(prefix)], prefix)) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func getEnvVar(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if len(entry) >= len(prefix) && (strings.HasPrefix(entry, prefix) || runtime.GOOS == "windows" && strings.EqualFold(entry[:len(prefix)], prefix)) {
			return entry[len(prefix):]
		}
	}
	return ""
}

func appendGitProxyConfig(env []string, proxyURL, caBundle string) []string {
	count, _ := strconv.Atoi(strings.TrimSpace(getEnvVar(env, "GIT_CONFIG_COUNT")))
	if count < 0 {
		count = 0
	}
	pairs := [][2]string{
		{"http.sslCAInfo", caBundle},
		{"http.proxy", proxyURL},
	}
	if runtime.GOOS == "windows" {
		// OpenSSL honors sslCAInfo. A command that still selects Schannel
		// (-c http.sslBackend=schannel) must use the same bundle; the proxy
		// certificate has no revocation endpoint to check.
		pairs = append(pairs,
			[2]string{"http.sslBackend", "openssl"},
			[2]string{"http.schannelUseSSLCAInfo", "true"},
			[2]string{"http.schannelCheckRevoke", "false"},
		)
	}
	for _, kv := range pairs {
		env = setEnvVar(env, fmt.Sprintf("GIT_CONFIG_KEY_%d", count), kv[0])
		env = setEnvVar(env, fmt.Sprintf("GIT_CONFIG_VALUE_%d", count), kv[1])
		count++
	}
	return setEnvVar(env, "GIT_CONFIG_COUNT", strconv.Itoa(count))
}
