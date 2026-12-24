package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestModelCatalogKeepsSelectionMadeWhileLoading(t *testing.T) {
	entered, release := make(chan struct{}, 8), make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"old","object":"model"},{"id":"new","object":"model"}]}`))
	}))
	defer provider.Close()
	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"Local": {Name: "Local", BaseURL: provider.URL + "/v1", APIKey: "key"}}
	root.Current = config.Current{Provider: "Local", Model: "old"}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}

	loading := make(chan string, 1)
	go func() { loading <- catalogCurrentModel(t, state.URL) }()
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		close(release)
		t.Fatal("the provider catalog was not requested")
	}
	request, err := http.NewRequest(http.MethodPut, state.URL+"/__solomon/current-model", strings.NewReader(`{"provider":"Local","model":"new"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("select model: %s", response.Status)
	}
	if got := <-loading; got != "new" {
		t.Errorf("model of the catalog being loaded = %q, want new", got)
	}
	if got := catalogCurrentModel(t, state.URL); got != "new" {
		t.Errorf("model of the cached catalog = %q, want new", got)
	}
	if _, err := config.UpdateCurrentModel("Local", "old"); err != nil {
		t.Fatal(err)
	}
	if got := catalogCurrentModel(t, state.URL); got != "old" {
		t.Errorf("model changed outside the API = %q, want old", got)
	}
}

func catalogCurrentModel(t *testing.T, serverURL string) string {
	t.Helper()
	response, err := http.Get(serverURL + "/__solomon/models")
	if err != nil {
		t.Error(err)
		return ""
	}
	defer response.Body.Close()
	var catalog struct {
		Current struct {
			Model string `json:"model"`
		} `json:"current"`
	}
	if err := json.NewDecoder(response.Body).Decode(&catalog); err != nil {
		t.Error(err)
	}
	return catalog.Current.Model
}
