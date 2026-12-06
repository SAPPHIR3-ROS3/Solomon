package test

import (
	"net"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsapi"
)

func TestOfflineLocalModelCatalogDoesNotNotify(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + listener.Addr().String() + "/v1"
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(logging.IsolateNotificationsForTest(t.TempDir()))

	if _, err := modelsapi.ListWithOpts(baseURL, "", modelsapi.ListOpts{AllModels: true}); err == nil {
		t.Fatal("expected a connection error from the offline provider")
	}
	entries, err := logging.ReadNotifications()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("unexpected notifications: %#v", entries)
	}
}
