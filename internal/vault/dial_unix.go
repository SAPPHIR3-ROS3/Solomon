//go:build linux || darwin

package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"golang.org/x/sys/unix"
)

// InstallCommand is the solomonh command that installs and starts its service.
// The installer looks for it in the binary: helpers without it have no service.
const InstallCommand = "vault-service-install"

// Installed reports whether this system has the vault service, running or not.
func Installed() bool {
	for _, path := range append(ServiceDefinitions(), SocketPath) {
		if _, err := os.Lstat(path); err == nil {
			return true
		}
	}
	return false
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

func dialService(ctx context.Context) (io.ReadWriteCloser, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", SocketPath)
	if errors.Is(err, fs.ErrNotExist) && !Installed() {
		return nil, errors.New("solomonh is not installed with the vault service; run: solomon install-permission-helper")
	}
	if err != nil {
		return nil, err
	}
	conn := connection.(*net.UnixConn)
	if err := verifyServer(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &socket{UnixConn: conn}, nil
}

func dialLauncher(ctx context.Context) (io.ReadWriteCloser, error) { return dialService(ctx) }

// verifyServer refuses a socket served by anyone but root: secrets are only
// sent to solomonh.
func verifyServer(conn *net.UnixConn) error {
	peer, err := peercred.Of(conn)
	if err != nil {
		return err
	}
	if peer.UID != 0 {
		return fmt.Errorf("%s is served by user %d, not by solomonh", SocketPath, peer.UID)
	}
	return nil
}

// launchFiles opens the daemon binary and its log as the calling user. They
// travel over the socket, so solomonh opens no path a user names.
func launchFiles(launch Launch) ([]*os.File, error) {
	executable, err := os.Open(launch.Executable)
	if err != nil {
		return nil, err
	}
	log, err := os.OpenFile(launch.Log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		_ = executable.Close()
		return nil, err
	}
	return []*os.File{executable, log}, nil
}

// socket sends the attached files with the first bytes of a message.
type socket struct {
	*net.UnixConn
	files []*os.File
}

func (s *socket) attach(files []*os.File) { s.files = files }

func (s *socket) Write(data []byte) (int, error) {
	if len(s.files) == 0 {
		return s.UnixConn.Write(data)
	}
	descriptors := make([]int, len(s.files))
	for index, file := range s.files {
		descriptors[index] = int(file.Fd())
	}
	s.files = nil
	written, _, err := s.WriteMsgUnix(data, unix.UnixRights(descriptors...), nil)
	if err != nil || written == len(data) {
		return written, err
	}
	rest, err := s.UnixConn.Write(data[written:])
	return written + rest, err
}
