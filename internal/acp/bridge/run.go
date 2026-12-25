package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/gorilla/websocket"
)

const finishTimeout = 15 * time.Second

// Run serves the editor on in and out until in ends. When the daemon restarts,
// the next message of the editor opens the same sessions again.
func Run(ctx context.Context, hello Hello, in io.Reader, out io.Writer) error {
	c := &client{ctx: ctx, hello: hello, out: out, track: newTracker()}
	if _, err := c.connect(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), maxMessageBytes)
	for scanner.Scan() {
		if err := c.forward(append([]byte(nil), scanner.Bytes()...)); err != nil {
			return err
		}
	}
	return errors.Join(scanner.Err(), c.finish())
}

type client struct {
	ctx        context.Context
	hello      Hello
	out        io.Writer
	track      *tracker
	connection *connection
}

type connection struct {
	socket *websocket.Conn
	closed chan struct{}
}

func (c *client) connect() (*connection, error) {
	if c.connection != nil {
		select {
		case <-c.connection.closed:
		default:
			return c.connection, nil
		}
		daemon.Forget()
	}
	socket, err := daemon.Dial(c.ctx, Path)
	if err != nil {
		return nil, err
	}
	if err := socket.WriteJSON(c.hello); err != nil {
		socket.Close()
		return nil, err
	}
	opened := &connection{socket: socket, closed: make(chan struct{})}
	go c.receive(opened)
	for _, message := range c.track.resume() {
		answered := c.track.expect(message.id)
		if err := socket.WriteJSON(message); err != nil {
			socket.Close()
			return nil, err
		}
		select {
		case <-answered:
		case <-opened.closed:
			return nil, errors.New("the Solomon daemon closed the connection")
		}
	}
	c.connection = opened
	return opened, nil
}

func (c *client) receive(from *connection) {
	defer func() {
		from.socket.Close()
		for _, id := range c.track.abandon() {
			c.fail(id, "the Solomon daemon stopped before answering; try again")
		}
		close(from.closed)
	}()
	for {
		_, message, err := from.socket.ReadMessage()
		if err != nil {
			return
		}
		if c.track.received(message) {
			c.write(message)
		}
	}
}

func (c *client) forward(message []byte) error {
	target, err := c.connect()
	request := c.track.sent(message)
	if err == nil {
		err = target.socket.WriteMessage(websocket.TextMessage, message)
	}
	if err == nil {
		return nil
	}
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if c.track.forget(request) {
		c.fail(request, err.Error())
	}
	return nil
}

func (c *client) finish() error {
	if c.connection == nil {
		return nil
	}
	if c.connection.socket.WriteMessage(websocket.BinaryMessage, nil) != nil {
		return nil
	}
	select {
	case <-c.connection.closed:
	case <-time.After(finishTimeout):
	}
	return nil
}

func (c *client) fail(id json.RawMessage, reason string) {
	message, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32603, "message": reason}})
	if err == nil {
		c.write(message)
	}
}

func (c *client) write(message []byte) {
	c.track.writing.Lock()
	defer c.track.writing.Unlock()
	fmt.Fprintf(c.out, "%s\n", message)
}
