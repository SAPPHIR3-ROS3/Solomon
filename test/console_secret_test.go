package test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

type screenWriter struct {
	want string
	seen strings.Builder
	then func()
}

func (w *screenWriter) Write(data []byte) (int, error) {
	w.seen.Write(data)
	if w.then != nil && strings.Contains(w.seen.String(), w.want) {
		w.then()
		w.then = nil
	}
	return len(data), nil
}

func TestTerminalFinishesAnAbandonedQuestionBeforeASecret(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	typed, typing := io.Pipe()
	defer typing.Close()
	waiting := make(chan struct{})
	var once sync.Once
	results := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		connection, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			results <- err
			return
		}
		defer connection.Close()
		session, err := console.Accept(r.Context(), connection)
		if err != nil {
			results <- err
			return
		}
		question, abandon := context.WithCancel(session.Context())
		go func() { <-waiting; abandon() }()
		if _, err := session.ReadLine(question); !errors.Is(err, context.Canceled) {
			results <- err
			return
		}
		secret, err := session.ReadSecret(session.Context(), secretrequest.Request{Label: "Password", Reason: "Log in"})
		if err == nil && string(secret.Reveal()) != requestedSecret {
			err = errors.New("wrong secret")
		}
		if err == nil {
			var line string
			if line, err = session.ReadLine(session.Context()); err == nil && line != "next\n" {
				err = errors.New("the next answer is " + line)
			}
		}
		results <- err
		session.Exit(nil)
	}))
	defer server.Close()
	daemon.SetForTest(server.URL)
	t.Cleanup(func() { daemon.SetForTest("") })

	in := readerFunc(func(data []byte) (int, error) {
		once.Do(func() { close(waiting) })
		return typed.Read(data)
	})
	out := &screenWriter{want: "Press Enter", then: func() { go io.WriteString(typing, "\n") }}
	if err := console.Run(t.Context(), console.Request{Command: console.CommandExec}, console.Terminal{In: in, Out: out,
		Secret: func(context.Context, secretrequest.Request) (*secureinput.Secret, error) {
			go io.WriteString(typing, "next\n")
			return secureinput.New([]byte(requestedSecret))
		}}); err != nil {
		t.Fatal(err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(data []byte) (int, error) { return f(data) }
