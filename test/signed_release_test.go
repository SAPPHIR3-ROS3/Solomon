package test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func TestSignedReleaseRequiresCurrentPublishedVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cache-Control") != "no-cache" {
			t.Error("release verification must revalidate online")
		}
		_, _ = fmt.Fprint(w, `{"tag_name":"v2026.1201.0"}`)
	}))
	defer server.Close()
	restore := updater.SetLatestReleaseAPIURL(server.URL)
	defer restore()

	if err := updater.VerifyCurrentSignedRelease(context.Background(), "v2026.1201.0-dev"); err == nil || !strings.Contains(err.Error(), "published") {
		t.Fatalf("development build: %v", err)
	}
	if err := updater.VerifyCurrentSignedRelease(context.Background(), "v2026.1121.0"); err == nil || !strings.Contains(err.Error(), "authorized release") {
		t.Fatalf("superseded release: %v", err)
	}
}
