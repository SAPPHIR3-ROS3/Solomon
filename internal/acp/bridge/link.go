// Package bridge carries ACP messages between the process that an editor
// starts and the daemon that answers. Each websocket text message is one
// JSON-RPC message; the first one is a Hello, an empty binary one ends the
// input of the editor.
package bridge

import (
	"bytes"
	"io"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/gorilla/websocket"
)

const (
	Path            = "/__solomon/acp"
	maxMessageBytes = 16 << 20
)

// Hello carries what only the process of the editor knows: the provider set in
// its environment, used when the saved configuration has none.
type Hello struct {
	Provider      *config.ExecProvider `json:"provider,omitempty"`
	ProviderError string               `json:"provider_error,omitempty"`
}

type Link struct {
	Hello      Hello
	connection *websocket.Conn
	writing    sync.Mutex
}

func Accept(connection *websocket.Conn) (*Link, error) {
	connection.SetReadLimit(maxMessageBytes)
	link := &Link{connection: connection}
	if err := connection.ReadJSON(&link.Hello); err != nil {
		return nil, err
	}
	return link, nil
}

func (l *Link) Write(message []byte) (int, error) {
	l.writing.Lock()
	defer l.writing.Unlock()
	if err := l.connection.WriteMessage(websocket.TextMessage, bytes.TrimSuffix(message, []byte("\n"))); err != nil {
		return 0, err
	}
	return len(message), nil
}

// Receive writes the messages of the editor to out, one per line.
func (l *Link) Receive(out io.Writer) error {
	for {
		kind, message, err := l.connection.ReadMessage()
		if err != nil {
			return err
		}
		if kind != websocket.TextMessage {
			return io.EOF
		}
		if _, err := out.Write(append(message, '\n')); err != nil {
			return err
		}
	}
}
