package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// Dialer opens one connection to the vault service.
type Dialer func(ctx context.Context) (io.ReadWriteCloser, error)

// Client sends one request per connection to the vault service.
type Client struct {
	Dial    Dialer
	Timeout time.Duration
}

// Default returns a client for the installed solomonh service.
func Default() *Client { return &Client{Dial: dialService, Timeout: 30 * time.Second} }

// Launcher returns a client for OpLaunch, which needs impersonation.
func Launcher() *Client { return &Client{Dial: dialLauncher, Timeout: 2 * time.Minute} }

// Status reports whether the vault is locked and uses a master password.
type Status struct {
	Locked   bool
	Password bool
}

func (c *Client) Get(ctx context.Context, key string) (string, error) {
	response, err := c.do(ctx, Request{Op: OpGet, Key: key})
	return response.Value, err
}

func (c *Client) Set(ctx context.Context, key, value string) error {
	_, err := c.do(ctx, Request{Op: OpSet, Key: key, Value: value})
	return err
}

func (c *Client) Delete(ctx context.Context, key string) error {
	_, err := c.do(ctx, Request{Op: OpDelete, Key: key})
	return err
}

func (c *Client) List(ctx context.Context) ([]string, error) {
	response, err := c.do(ctx, Request{Op: OpList})
	return response.Keys, err
}

func (c *Client) Unlock(ctx context.Context, password string) error {
	_, err := c.do(ctx, Request{Op: OpUnlock, Password: password})
	return err
}

func (c *Client) Lock(ctx context.Context) error {
	_, err := c.do(ctx, Request{Op: OpLock})
	return err
}

// SetPassword enables the master password, changes it, or with an empty next
// password returns to key file mode. current is the existing master password
// in password mode. solomonh accepts it only shortly after Authorize.
func (c *Client) SetPassword(ctx context.Context, current, next string) error {
	_, err := c.do(ctx, Request{Op: OpSetPassword, Password: current, Value: next})
	return err
}

// Export returns every entry sealed with exportPassword. It needs the master
// password: without one, no process can export the vault.
func (c *Client) Export(ctx context.Context, master, exportPassword string) ([]byte, error) {
	response, err := c.do(ctx, Request{Op: OpExport, Password: master, Value: exportPassword})
	return response.Data, err
}

// Import merges a backup made by Export; imported values replace existing
// ones. It needs the master password and the backup password.
func (c *Client) Import(ctx context.Context, data []byte, master, backupPassword string) error {
	_, err := c.do(ctx, Request{Op: OpImport, Data: data, Password: master, Value: backupPassword})
	return err
}

// Authorize lets user change its master password for a short time. Only an
// elevated administrator process may send it.
func (c *Client) Authorize(ctx context.Context, user string) error {
	_, err := c.do(ctx, Request{Op: OpAuthorize, Key: user})
	return err
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	response, err := c.do(ctx, Request{Op: OpStatus})
	return Status{Locked: response.Locked, Password: response.Password}, err
}

// ProxyCA returns a PEM bundle: a new intermediate, the root that signed it,
// and the intermediate key. The root key never leaves solomonh.
func (c *Client) ProxyCA(ctx context.Context) ([]byte, error) {
	response, err := c.do(ctx, Request{Op: OpProxyCA})
	return response.Data, err
}

// Launch asks solomonh to start the daemon; it returns the daemon PID.
func (c *Client) Launch(ctx context.Context, launch Launch) (int, error) {
	files, err := launchFiles(launch)
	if err != nil {
		return 0, err
	}
	defer func() {
		for _, file := range files {
			_ = file.Close()
		}
	}()
	response, err := c.do(ctx, Request{Op: OpLaunch, Launch: &launch}, files...)
	return response.PID, err
}

// ServiceReady reports whether the vault service answers.
func ServiceReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// To a process that is no daemon the service answers with a refusal.
	if _, err := Default().Status(ctx); err != nil && !errors.Is(err, ErrDenied) {
		return err
	}
	return nil
}

func (c *Client) do(ctx context.Context, request Request, files ...*os.File) (Response, error) {
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	conn, err := c.Dial(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("the solomonh vault service is unavailable: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if carrier, ok := conn.(interface{ attach([]*os.File) }); ok {
		carrier.attach(files)
	}
	request.Protocol = ProtocolVersion
	if err := WriteMessage(conn, request); err != nil {
		return Response{}, err
	}
	var response Response
	if err := ReadMessage(conn, &response); err != nil {
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		return Response{}, fmt.Errorf("read vault response: %w", err)
	}
	if response.Protocol != ProtocolVersion {
		return Response{}, fmt.Errorf("the solomonh vault service speaks protocol %d, Solomon needs %d", response.Protocol, ProtocolVersion)
	}
	if !response.OK {
		return response, &Error{Code: response.Code, Message: response.Error}
	}
	return response, nil
}
