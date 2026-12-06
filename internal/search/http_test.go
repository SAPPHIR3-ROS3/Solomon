package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestSearchApprovesInitialAndRedirectEndpoints(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			http.Redirect(w, r, "/results?token=private", http.StatusFound)
			return
		}
		if r.URL.Query().Get("token") != "private" {
			t.Error("the upstream request lost its query parameters")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	var urls []string
	ctx := webaccess.WithPolicy(context.Background(), "ask-new-links", func(_ context.Context, req webaccess.Request, _ string) error {
		if !req.Reusable || len(req.Sections) == 0 {
			t.Errorf("search endpoint cannot be approved permanently: %+v", req)
		}
		urls = append(urls, req.URL)
		return nil
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/search?q=private", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := doSearchRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if want := []string{server.URL + "/search", server.URL + "/results"}; !reflect.DeepEqual(urls, want) {
		t.Fatalf("approval URLs = %v, want %v", urls, want)
	}
}
