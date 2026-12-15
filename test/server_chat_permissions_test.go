package test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerRuntimePersistsPermissionsPerChat(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, firstID := createServerTestChat(t, server.URL)
	collection := server.URL + "/__solomon/projects/" + projectID + "/chats"
	firstURL := collection + "/" + firstID

	type permissions struct {
		ID         string `json:"id"`
		FileAccess string `json:"fileAccess"`
		WebAccess  string `json:"webAccess"`
	}
	assertPermissions := func(endpoint, files, web string) {
		t.Helper()
		response, err := http.Get(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		var actual permissions
		decodeServerTestJSON(t, response, &actual)
		if response.StatusCode != http.StatusOK || actual.FileAccess != files || actual.WebAccess != web {
			t.Fatalf("GET %s = %d, %+v; want file access %q and web access %q", endpoint, response.StatusCode, actual, files, web)
		}
	}
	patch := func(endpoint, json string, want int) map[string]string {
		t.Helper()
		request, err := http.NewRequest(http.MethodPatch, endpoint+"/permissions", strings.NewReader(json))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("PATCH %s = %d; want %d", endpoint, response.StatusCode, want)
		}
		if want != http.StatusOK {
			return nil
		}
		var saved map[string]string
		decodeServerTestJSON(t, response, &saved)
		return saved
	}

	policy := agentpermissions.Active()
	files, web := "none", "none"
	if files == policy.Files {
		files = policy.MaxFiles
	}
	if web == policy.Web {
		web = policy.MaxWeb
	}
	if files == policy.Files || web == policy.Web {
		t.Skip("the active policy must allow a non-default level for both categories")
	}
	assertPermissions(firstURL, "", "")
	response := postJSONForServerTest(t, collection, map[string]string{"fileAccess": files, "webAccess": policy.Web})
	var second permissions
	decodeServerTestJSON(t, response, &second)
	if response.StatusCode != http.StatusCreated || second.ID == "" || second.FileAccess != files || second.WebAccess != "" {
		t.Fatalf("created chat = %d, %+v", response.StatusCode, second)
	}
	secondURL := collection + "/" + second.ID

	stale, err := chatstore.ReadSession(projectID, firstID)
	if err != nil {
		t.Fatal(err)
	}
	patch(firstURL, fmt.Sprintf(`{"fileAccess":%q}`, files), http.StatusOK)
	patch(firstURL, fmt.Sprintf(`{"webAccess":%q}`, web), http.StatusOK)
	patch(firstURL, `{"fileAccess":"invalid","webAccess":"ask"}`, http.StatusBadRequest)
	if err := chatstore.WriteSession(projectID, stale); err != nil {
		t.Fatal(err)
	}

	assertPermissions(firstURL, files, web)
	assertPermissions(secondURL, files, "")
	if saved := patch(firstURL, fmt.Sprintf(`{"fileAccess":%q}`, policy.Files), http.StatusOK); len(saved) != 1 || saved["fileAccess"] != "" {
		t.Fatalf("restoring global file access returned %+v", saved)
	}
	assertPermissions(firstURL, "", web)
	if saved := patch(firstURL, fmt.Sprintf(`{"webAccess":%q}`, policy.Web), http.StatusOK); len(saved) != 1 || saved["webAccess"] != "" {
		t.Fatalf("restoring global web access returned %+v", saved)
	}
	assertPermissions(firstURL, "", "")
}
