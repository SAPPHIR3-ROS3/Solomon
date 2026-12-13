package test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"solomon-tui-prototypes/daemon"
	"testing"
	"time"

	"solomon-tui-prototypes/attachments"
)

func TestDroppedAttachmentsPreserveBytesNamesAndKinds(t *testing.T) {
	dir := t.TempDir()
	png, err := os.ReadFile("../fixtures/preview.png")
	if err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(dir, "screen shot.png")
	pdfPath := filepath.Join(dir, "report.pdf")
	pdf := []byte("%PDF-1.7\nexample")
	for path, data := range map[string][]byte{imagePath: png, pdfPath: pdf} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	files, handled, err := attachments.ReadPaths("'" + imagePath + "' '" + pdfPath + "'")
	if err != nil || !handled || len(files) != 2 {
		t.Fatalf("drop: %+v %v %v", files, handled, err)
	}
	if files[0].Name != "screen shot.png" || files[0].Kind == "file" || files[1].Name != "report.pdf" || files[1].Kind != "file" {
		t.Fatalf("incorrect metadata: %+v", files)
	}
	for index, expected := range [][]byte{png, pdf} {
		encoded := files[index].Data
		comma := 0
		for encoded[comma] != ',' {
			comma++
		}
		actual, err := base64.StdEncoding.DecodeString(encoded[comma+1:])
		if err != nil || !reflect.DeepEqual(actual, expected) {
			t.Fatalf("attachment bytes changed: %v", err)
		}
	}
}

func TestDropPathsAndLimits(t *testing.T) {
	for text, expected := range map[string][]string{
		"'/tmp/screen shot.png' /tmp/report.pdf":                {"/tmp/screen shot.png", "/tmp/report.pdf"},
		"file:///tmp/screen%20shot.png\nfile:///tmp/report.pdf": {"/tmp/screen shot.png", "/tmp/report.pdf"},
		`/tmp/screen\ shot.png`:                                 {"/tmp/screen shot.png"},
	} {
		actual, ok := attachments.Paths(text)
		if !ok || !reflect.DeepEqual(actual, expected) {
			t.Fatalf("%q: %v %v", text, actual, ok)
		}
	}
	for _, text := range []string{"ordinary text", "/help", "file://remote/tmp/image.png", "'/tmp/unclosed"} {
		if _, ok := attachments.Paths(text); ok {
			t.Fatalf("accepted text as drop: %q", text)
		}
	}
	path := filepath.Join(t.TempDir(), "large.pdf")
	if err := os.WriteFile(path, make([]byte, attachments.MaxBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, handled, err := attachments.ReadPaths(path); !handled || err == nil {
		t.Fatalf("oversize: %v %v", handled, err)
	}
}

func TestClipboardUsesImageBytes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux clipboard command fixture")
	}
	data, err := os.ReadFile("../fixtures/preview.png")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "clipboard.png")
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, "wl-paste")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexec /bin/cat \"$SOLOMON_TEST_CLIPBOARD\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SOLOMON_TEST_CLIPBOARD", source)
	image, err := attachments.Clipboard()
	if err != nil || image.Data == "" || image.Kind == "file" {
		t.Fatalf("clipboard: %+v %v", image, err)
	}
}

func TestDaemonSendsMixedAttachmentsInSeparateFields(t *testing.T) {
	home := t.TempDir()
	var state daemon.State
	var received struct {
		Content       string
		Images, Files []daemon.Image
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "server": state})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: done\ndata: {}\n\n")
	}))
	defer server.Close()
	state = daemon.State{PID: 123, URL: server.URL, Home: home, StartedAt: time.Now().UTC()}
	dir := filepath.Join(home, "run", "server")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	client, err := daemon.Discover(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	images := []daemon.Image{{Name: "screen.png", Data: "data:image/png;base64,AQID", Tag: "[img-1: screen.png]"}, {Name: "report.pdf", Data: "data:application/pdf;base64,JVBERg==", Tag: "[file-2: report.pdf]", Kind: "file"}}
	err = client.SendImages(context.Background(), "project", "chat", "attached", images, func(daemon.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if received.Content != "attached" || len(received.Images) != 1 || len(received.Files) != 1 || received.Files[0].Tag != images[1].Tag || received.Images[0].Data != images[0].Data {
		t.Fatalf("wire payload: %+v", received)
	}
}
