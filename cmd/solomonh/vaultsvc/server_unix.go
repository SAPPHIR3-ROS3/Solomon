//go:build linux || darwin

package vaultsvc

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/unix"
)

// requestTimeout is how long a client may take to send its request.
const requestTimeout = 10 * time.Second

// Serve answers vault requests on vault.SocketPath until ctx ends.
func Serve(ctx context.Context, service *Service, launcher *Launcher) error {
	if err := ensureDir(filepath.Dir(vault.SocketPath)); err != nil {
		return err
	}
	if err := os.Remove(vault.SocketPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: vault.SocketPath, Net: "unix"})
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	defer listener.Close()
	// Every user may connect; what each may do depends on the process.
	if err := os.Chmod(vault.SocketPath, 0o666); err != nil {
		return err
	}
	dirs := &vaultDirs{}
	for {
		conn, err := listener.AcceptUnix()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if errors.Is(err, unix.EMFILE) || errors.Is(err, unix.ENFILE) || errors.Is(err, unix.ECONNABORTED) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return err
		}
		go handleConnection(ctx, conn, service, launcher, dirs)
	}
}

func handleConnection(ctx context.Context, conn *net.UnixConn, service *Service, launcher *Launcher, dirs *vaultDirs) {
	defer conn.Close()
	peer, err := peercred.Of(conn)
	if err != nil {
		return
	}
	// Decided before the request arrives: a process that connects first and
	// becomes a daemon later is not one.
	user, daemon := launcher.Caller(uint32(peer.PID))
	_ = conn.SetReadDeadline(time.Now().Add(requestTimeout))
	reader := &fileReader{conn: conn}
	defer reader.close()
	var request vault.Request
	if err := vault.ReadMessage(reader, &request); err != nil {
		return
	}
	respond := func() vault.Response {
		if request.Protocol != vault.ProtocolVersion {
			return service.Handle(Caller{}, request)
		}
		switch {
		case request.Op == vault.OpAuthorize:
			// Only the elevated solomonh runs as root; no process of the user
			// becomes it without the password of an administrator.
			if peer.UID != 0 {
				return errorResponse(vault.ErrUnauthorized)
			}
			if _, err := strconv.ParseUint(request.Key, 10, 32); err != nil {
				return errorResponse(&vault.Error{Code: vault.CodeInvalid, Message: "invalid user"})
			}
			service.Authorize(request.Key)
			return vault.Response{Protocol: vault.ProtocolVersion, OK: true}
		case request.Op == vault.OpLaunch:
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			pid, err := launcher.Launch(ctx, peer, reader.files, request.Launch)
			if err != nil {
				log.Printf("vault launch refused: %v", err)
				return errorResponse(err)
			}
			return vault.Response{Protocol: vault.ProtocolVersion, OK: true, PID: pid}
		case !daemon:
			return errorResponse(vault.ErrDenied)
		}
		dir, err := dirs.open(user)
		if err != nil {
			log.Printf("vault directory for user %s: %v", user, err)
			return errorResponse(err)
		}
		return service.Handle(Caller{User: user, Dir: dir}, request)
	}
	_ = vault.WriteMessage(conn, respond())
}

// fileReader reads a connection and keeps the files sent with the first bytes.
type fileReader struct {
	conn  *net.UnixConn
	begun bool
	files []*os.File
}

func (r *fileReader) Read(data []byte) (int, error) {
	if r.begun {
		return r.conn.Read(data)
	}
	r.begun = true
	control := make([]byte, unix.CmsgSpace(2*4))
	n, controlled, _, _, err := r.conn.ReadMsgUnix(data, control)
	if err != nil {
		return n, err
	}
	messages, err := unix.ParseSocketControlMessage(control[:controlled])
	if err != nil {
		return n, err
	}
	for _, message := range messages {
		descriptors, err := unix.ParseUnixRights(&message)
		if err != nil {
			continue
		}
		for _, descriptor := range descriptors {
			r.files = append(r.files, os.NewFile(uintptr(descriptor), "client file"))
		}
	}
	return n, nil
}

func (r *fileReader) close() {
	for _, file := range r.files {
		_ = file.Close()
	}
}
