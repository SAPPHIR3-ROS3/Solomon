//go:build linux

package test

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func copyFilesToTestClipboard(t *testing.T, paths ...string) chan error {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "wayland-test")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	t.Setenv("WAYLAND_DISPLAY", socket)
	t.Setenv("DISPLAY", "")
	var list strings.Builder
	for _, path := range paths {
		list.WriteString("file://" + strings.ReplaceAll(path, " ", "%20") + "\r\n")
	}
	result := make(chan error, 1)
	go func() {
		conn, err := listener.AcceptUnix()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		result <- serveWaylandClipboard(conn, "ext_data_control_manager_v1", "text/uri-list", []byte(list.String()))
	}()
	return result
}

func TestCopiedFilesAttachWithClipboardPaste(t *testing.T) {
	dir := t.TempDir()
	clip, report := filepath.Join(dir, "my clip.mp4"), filepath.Join(dir, "report.pdf")
	copyVideoFixture(t, "h264.mp4", clip)
	if err := os.WriteFile(report, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	served := copyFilesToTestClipboard(t, clip, report)
	tags, ok := rt.ClipboardPasteForTest()
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if !ok || tags != "[img-0] [file-0: report.pdf] " {
		t.Fatalf("pasted %q, %t", tags, ok)
	}
	if filepath.Ext(rt.Session.ImageFiles[0]) != ".mp4" || rt.Session.FileAttachments["[file-0: report.pdf]"] != report {
		t.Fatalf("attachments: %v %v", rt.Session.ImageFiles, rt.Session.FileAttachments)
	}
}
