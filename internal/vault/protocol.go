// Package vault is Solomon's client for the secrets vault that the solomonh
// service owns. Values travel only over the local helper channel and stay in
// memory; see docs/architecture/vault.md.
package vault

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ProtocolVersion is sent in every message. Solomon and solomonh from
// different releases interoperate as long as they share this version.
const ProtocolVersion = 1

const maxMessage = 1 << 20

// Operations.
const (
	OpGet         = "get"
	OpSet         = "set"
	OpDelete      = "delete"
	OpList        = "list"
	OpUnlock      = "unlock"
	OpLock        = "lock"
	OpSetPassword = "set_password"
	OpExport      = "export"
	OpImport      = "import"
	OpStatus      = "status"
	OpLaunch      = "launch"
	OpAuthorize   = "authorize"
	// OpProxyCA returns a fresh proxy CA intermediate (PEM bundle in Data:
	// intermediate, root, intermediate key) signed by the user's root, which
	// solomonh keeps in the vault and trusts in LocalMachine\Root.
	OpProxyCA = "proxy_ca"
)

// Error codes.
const (
	CodeLocked        = "locked"
	CodeNotFound      = "not_found"
	CodeWrongPassword = "wrong_password"
	CodeDenied        = "denied"
	CodeInvalid       = "invalid"
	CodeProtocol      = "protocol"
	CodeInternal      = "internal"
	CodeNoPassword    = "no_password"
	CodeUnauthorized  = "unauthorized"
)

// Request is one client message. Password is the current master password
// where an operation requires it; Value carries the new master password
// (set_password), the export or backup password (export, import), or the
// entry value (set).
type Request struct {
	Protocol int     `json:"protocol"`
	Op       string  `json:"op"`
	Key      string  `json:"key,omitempty"`
	Value    string  `json:"value,omitempty"`
	Password string  `json:"password,omitempty"`
	Data     []byte  `json:"data,omitempty"`
	Launch   *Launch `json:"launch,omitempty"`
}

// Launch asks solomonh to start the daemon from a verified, protected copy of
// Executable. Log receives the daemon's output.
type Launch struct {
	Executable string   `json:"executable"`
	Version    string   `json:"version"`
	Args       []string `json:"args"`
	Env        []string `json:"env"`
	Dir        string   `json:"dir"`
	Log        string   `json:"log"`
	// Umask is the file mode mask of the calling process (Linux, macOS).
	Umask int `json:"umask,omitempty"`
}

// Response answers one Request.
type Response struct {
	Protocol int      `json:"protocol"`
	OK       bool     `json:"ok"`
	Code     string   `json:"code,omitempty"`
	Error    string   `json:"error,omitempty"`
	Value    string   `json:"value,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	Data     []byte   `json:"data,omitempty"`
	Locked   bool     `json:"locked,omitempty"`
	Password bool     `json:"password,omitempty"`
	PID      int      `json:"pid,omitempty"`
}

// Error is a failure reported by the vault service.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return "vault: " + e.Message }

// Sentinel errors matched with errors.Is.
var (
	ErrLocked        = &Error{Code: CodeLocked, Message: "the vault is locked"}
	ErrNotFound      = &Error{Code: CodeNotFound, Message: "no such key"}
	ErrWrongPassword = &Error{Code: CodeWrongPassword, Message: "wrong master password"}
	ErrDenied        = &Error{Code: CodeDenied, Message: "this process may not use the vault"}
	ErrNoPassword    = &Error{Code: CodeNoPassword, Message: "this operation needs a master password; set one first"}
	ErrUnauthorized  = &Error{Code: CodeUnauthorized, Message: "changing the master password needs administrator authorization through solomonh"}
)

func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

// WriteMessage writes one length-prefixed JSON message.
func WriteMessage(w io.Writer, message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > maxMessage {
		return fmt.Errorf("vault message too large")
	}
	frame := make([]byte, 4+len(data))
	binary.BigEndian.PutUint32(frame, uint32(len(data)))
	copy(frame[4:], data)
	_, err = w.Write(frame)
	return err
}

// ReadMessage reads one length-prefixed JSON message into message.
func ReadMessage(r io.Reader, message any) error {
	var size [4]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return err
	}
	length := binary.BigEndian.Uint32(size[:])
	if length == 0 || length > maxMessage {
		return errors.New("invalid vault message length")
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	return json.Unmarshal(data, message)
}
