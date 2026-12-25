package test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestModelCatalogIsSharedByTheDaemon(t *testing.T) {
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		io.WriteString(w, `{"data":[{"id":"zeta"},{"id":"alpha","reasoning":{"supported_efforts":["low","high"]}}]}`)
	}))
	defer provider.Close()
	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	broken := httptest.NewServer(http.NotFoundHandler())
	defer broken.Close()
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{
		"Local":  {Name: "Local", BaseURL: provider.URL + "/v1", APIKey: "key"},
		"Broken": {Name: "Broken", BaseURL: broken.URL + "/v1", APIKey: "key"},
	}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if ids, err := catalog.Models(t.Context(), root, root.Providers["Local"]); err != nil || !slices.Equal(ids, []string{"zeta", "alpha"}) {
		t.Fatal(ids, err)
	}

	daemon.SetForTest(state.URL)
	catalog.Remote = catalog.FromDaemon
	t.Cleanup(func() {
		catalog.Remote = nil
		daemon.SetForTest("")
	})
	found, err := catalog.Load(context.Background(), root, config.ProviderList(root), false)
	if err != nil || len(found) != 2 {
		t.Fatal(found, err)
	}
	for _, listed := range found {
		if listed.Provider == "Broken" && (listed.Error == "" || listed.Complete) {
			t.Errorf("broken provider = %+v", listed)
		}
		if listed.Provider == "Local" && (!listed.Complete || !slices.Equal(listed.Models, []string{"zeta", "alpha"})) {
			t.Errorf("local provider = %+v", listed)
		}
	}
	if requests.Load() != 1 {
		t.Errorf("the provider was asked %d times, want 1", requests.Load())
	}
	if _, err := catalog.Load(context.Background(), root, []config.Provider{*root.Providers["Local"]}, true); err != nil || requests.Load() != 2 {
		t.Errorf("refresh: %d requests, %v", requests.Load(), err)
	}
	if levels := config.ModelReasoning(root.Providers["Local"], "alpha").Levels; !slices.Equal(levels, []string{"low", "high"}) {
		t.Errorf("reasoning levels = %v", levels)
	}
}
