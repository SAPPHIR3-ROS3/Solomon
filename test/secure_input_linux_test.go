package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/sys/unix"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw/listener"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

const secureInputChildEnv = "SOLOMON_TEST_SECURE_INPUT_CHILD"

type secretResult struct {
	secret *secureinput.Secret
	err    error
}

func openTestTerminal(t *testing.T) (master, terminal *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Skip("no pseudo terminals:", err)
	}
	master = os.NewFile(uintptr(fd), "/dev/ptmx")
	t.Cleanup(func() { master.Close() })
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	slave, err := unix.Open(fmt.Sprintf("/dev/pts/%d", number), unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	terminal = os.NewFile(uintptr(slave), "terminal")
	t.Cleanup(func() { terminal.Close() })
	return master, terminal
}

func readScreenUntil(t *testing.T, master *os.File, want string) string {
	t.Helper()
	if err := master.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var screen []byte
	chunk := make([]byte, 1024)
	for !bytes.Contains(screen, []byte(want)) {
		n, err := master.Read(chunk)
		screen = append(screen, chunk[:n]...)
		if err != nil {
			t.Fatalf("screen = %q, waiting for %q: %v", screen, want, err)
		}
	}
	return string(screen)
}

func startSecretRead(ctx context.Context, terminal *os.File, prompt string) <-chan secretResult {
	done := make(chan secretResult, 1)
	go func() {
		secret, err := secureinput.ReadTerminal(ctx, terminal, prompt)
		done <- secretResult{secret, err}
	}()
	return done
}

func terminalMode(t *testing.T, terminal *os.File) unix.Termios {
	t.Helper()
	mode, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	return *mode
}

func typeKeys(t *testing.T, master *os.File, keys string) {
	t.Helper()
	if _, err := master.WriteString(keys); err != nil {
		t.Fatal(err)
	}
}

func TestSecureInputHidesTheSecretAndRestoresTheTerminal(t *testing.T) {
	master, terminal := openTestTerminal(t)
	before := terminalMode(t, terminal)
	done := startSecretRead(t.Context(), terminal, "Password: ")
	screen := readScreenUntil(t, master, "Password: ")
	during := terminalMode(t, terminal)
	if during.Lflag&unix.ECHO != 0 || during.Lflag&unix.ICANON == 0 {
		t.Fatalf("Lflag = %#x, want canonical input without echo", during.Lflag)
	}
	typeKeys(t, master, "wrong\x7f\x7f\x7f\x7f\x7fhunter2 è\r")
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	if string(got.secret.Reveal()) != "hunter2 è" {
		t.Fatalf("secret = %q", got.secret.Reveal())
	}
	screen += readScreenUntil(t, master, "\n")
	if strings.TrimSpace(screen) != "Password:" {
		t.Fatalf("screen = %q", screen)
	}
	if after := terminalMode(t, terminal); after != before {
		t.Fatalf("terminal mode = %+v, want %+v", after, before)
	}
}

func TestSecureInputDropsKeysTypedBeforeThePrompt(t *testing.T) {
	master, terminal := openTestTerminal(t)
	typeKeys(t, master, "typed too early\r")
	readScreenUntil(t, master, "\n")
	done := startSecretRead(t.Context(), terminal, "Password: ")
	readScreenUntil(t, master, "Password: ")
	typeKeys(t, master, "right\r")
	if got := <-done; got.err != nil || string(got.secret.Reveal()) != "right" {
		t.Fatalf("result = %v, %v", got.secret, got.err)
	}
}

func TestSecureInputCancelLeavesNothingToRead(t *testing.T) {
	for name, cancelWith := range map[string]string{"ctrl+c": "\x03", "ctrl+d": "\x04", "context": ""} {
		t.Run(name, func(t *testing.T) {
			master, terminal := openTestTerminal(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := startSecretRead(ctx, terminal, "Password: ")
			readScreenUntil(t, master, "Password: ")
			typeKeys(t, master, "half a secret"+cancelWith)
			want := secureinput.ErrCancelled
			if cancelWith == "" {
				cancel()
				want = context.Canceled
			}
			if got := <-done; !errors.Is(got.err, want) || got.secret != nil {
				t.Fatalf("result = %v, %v", got.secret, got.err)
			}
			typeKeys(t, master, "next\r")
			line := make([]byte, 64)
			n, err := terminal.Read(line)
			if err != nil || string(line[:n]) != "next\n" {
				t.Fatalf("next line = %q, %v", line[:n], err)
			}
		})
	}
}

func TestSecureInputAcceptsAPasteAndCleansThePrompt(t *testing.T) {
	master, terminal := openTestTerminal(t)
	done := startSecretRead(t.Context(), terminal, "Host\x1b[2J\r\nname: ")
	screen := readScreenUntil(t, master, "name: ")
	if screen != "Host[2Jname: " {
		t.Fatalf("screen = %q", screen)
	}
	typeKeys(t, master, "\x1b[200~pasted\x1b[201~\r")
	if got := <-done; got.err != nil || string(got.secret.Reveal()) != "pasted" {
		t.Fatalf("result = %v, %v", got.secret, got.err)
	}
}

func TestSecureInputRejectsATruncatedSecret(t *testing.T) {
	master, terminal := openTestTerminal(t)
	done := startSecretRead(t.Context(), terminal, "Password: ")
	readScreenUntil(t, master, "Password: ")
	typeKeys(t, master, strings.Repeat("a", 4000))
	typeKeys(t, master, strings.Repeat("b", 200)+"\r")
	if got := <-done; !errors.Is(got.err, secureinput.ErrTooLong) {
		t.Fatalf("result = %v, %v", got.secret, got.err)
	}
}

func TestSecretNeverPrintsOrSerializes(t *testing.T) {
	master, terminal := openTestTerminal(t)
	done := startSecretRead(t.Context(), terminal, "Password: ")
	readScreenUntil(t, master, "Password: ")
	typeKeys(t, master, "hunter2\r")
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("read", "secret", got.secret)
	printed := fmt.Sprintf("%v %+v %#v %s %q %x %d", got.secret, got.secret, got.secret, got.secret, got.secret, got.secret, *got.secret) + log.String()
	if strings.Contains(printed, "hunter2") || strings.Contains(printed, "68756e74657232") || strings.Contains(printed, "104 117") {
		t.Fatalf("printed = %s", printed)
	}
	if data, err := json.Marshal(map[string]any{"secret": got.secret}); err == nil {
		t.Fatalf("serialized as %s", data)
	}
	kept := got.secret.Reveal()
	got.secret.Clear()
	if len(got.secret.Reveal()) != 0 || !bytes.Equal(kept, make([]byte, len(kept))) {
		t.Fatalf("after Clear the memory holds %q", kept)
	}
}

func TestProviderKeyUsesHiddenInput(t *testing.T) {
	pio := config.PromptIO{
		ReadLine:   func(string) (string, error) { t.Fatal("the key was read in clear"); return "", nil },
		ReadSecret: func(string) (string, error) { return " key ", nil },
	}
	if key, err := config.ReadPromptSecret(pio, "API key: "); err != nil || key != "key" {
		t.Fatalf("key = %q, %v", key, err)
	}
}

func TestSecureInputTakesTheKeyboardFromTheTurnListener(t *testing.T) {
	master, terminal := openTestTerminal(t)
	child := exec.Command(os.Args[0], "-test.run=^TestSecureInputChild$")
	child.Env = append(os.Environ(), secureInputChildEnv+"=1")
	child.Stdin, child.Stdout, child.Stderr = terminal, terminal, terminal
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	readScreenUntil(t, master, "Password: ")
	for _, key := range "/btw a/b/c" {
		typeKeys(t, master, string(key))
	}
	typeKeys(t, master, "\r")
	screen := readScreenUntil(t, master, "length 10 collected 0")
	if strings.Contains(screen, "a/b") {
		t.Fatalf("screen = %q", screen)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalClientHidesTheLocalKeyboardDuringSecretInput(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	directory := t.TempDir()
	connection, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/__solomon/terminal?path="+url.QueryEscape(directory), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	var session struct {
		ID string `json:"id"`
	}
	if err := connection.ReadJSON(&session); err != nil || session.ID == "" {
		t.Fatalf("terminal handshake: id=%q err=%v", session.ID, err)
	}
	go func() {
		for {
			if _, _, err := connection.ReadMessage(); err != nil {
				return
			}
		}
	}()

	master, terminal := openTestTerminal(t)
	client := exec.Command(buildTerminalClient(t), directory)
	client.Env = append(os.Environ(), "SOLOMON_SERVER_URL="+server.URL, "SOLOMON_TUI_TERMINAL_ID="+session.ID)
	client.Stdin, client.Stdout, client.Stderr = terminal, terminal, terminal
	client.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Process.Kill(); _ = client.Wait() }()

	command := fmt.Sprintf("%s=1 '%s' -test.run='^TestSecureInputChild$'\r", secureInputChildEnv, os.Args[0])
	if err := connection.WriteMessage(websocket.BinaryMessage, []byte(command)); err != nil {
		t.Fatal(err)
	}
	screen := readScreenUntil(t, master, "Password: ")
	if mode := terminalMode(t, terminal); mode.Lflag&unix.ECHO != 0 || mode.Lflag&unix.ICANON == 0 {
		t.Fatalf("local Lflag = %#x, want canonical input without echo", mode.Lflag)
	}
	typeKeys(t, master, "hunterr\x7f2\r")
	screen += readScreenUntil(t, master, "length 7 collected 0")
	if strings.Contains(screen, "hunter") {
		t.Fatalf("screen = %q", screen)
	}
	if mode := terminalMode(t, terminal); mode.Lflag&unix.ICANON != 0 {
		t.Fatalf("local Lflag = %#x, want raw input again", mode.Lflag)
	}
}

func buildTerminalClient(t *testing.T) string {
	t.Helper()
	source, err := filepath.Abs("../cmd/solomon/desktop_external.go")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	const setup = "func prepareDesktop() (string, error) {\n"
	withoutDesktop := strings.Replace(string(original), setup, setup+"\tif len(os.Args) > 0 {\n\t\treturn \"\", nil\n\t}\n", 1)
	if withoutDesktop == string(original) {
		t.Fatal("desktop setup insertion point missing")
	}
	directory := t.TempDir()
	replacement := filepath.Join(directory, "desktop_external.go")
	if err := os.WriteFile(replacement, []byte(withoutDesktop), 0600); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{source: replacement}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := filepath.Join(directory, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(directory, "solomon")
	build := exec.Command("go", "build", "-buildvcs=false", "-overlay", overlayPath, "-o", binary, "./cmd/solomon")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	return binary
}

func TestSecureInputChild(t *testing.T) {
	if os.Getenv(secureInputChildEnv) == "" {
		t.Skip("helper process")
	}
	collected := 0
	keys := listener.New(func() (string, bool) { collected++; return "", false }, func(string) {}, func() {}, func() {}, nil)
	keys.Start()
	value, err := secureinput.ReadString(t.Context(), "Password: ")
	keys.Stop()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("length %d collected %d\n", len(value), collected)
}
