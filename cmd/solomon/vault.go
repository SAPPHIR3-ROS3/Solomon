package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/term"
)

const vaultUsage = `usage: solomon vault <command>
  status            lock state, master password, stored keys
  lock | unlock     lock the vault, or unlock it with the master password
  delete <key>      remove one stored secret
  password          set, change or (with --remove) remove the master password; asks for administrator consent
  export <file>     write an encrypted backup (needs the master password)
  import <file>     merge an encrypted backup (needs the master password)`

// runVault manages the secrets vault through the running daemon, the only
// process solomonh lets use it. Secret values are never printed.
func runVault(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(vaultUsage)
	}
	ctx := context.Background()
	switch {
	case args[0] == "status" && len(args) == 1:
		var status serverruntime.VaultStatus
		if err := vaultRequest(ctx, http.MethodGet, "", nil, &status); err != nil {
			return err
		}
		printVaultStatus(stdout, status)
		return nil
	case args[0] == "lock" && len(args) == 1:
		status, err := availableVault(ctx)
		if err != nil {
			return err
		}
		if !status.Password {
			return errors.New("the vault has no master password: it would open again by itself; set one with solomon vault password")
		}
		return vaultDone(stdout, "Vault locked.", vaultRequest(ctx, http.MethodPost, "/lock", nil, nil))
	case args[0] == "unlock" && len(args) == 1:
		status, err := availableVault(ctx)
		if err != nil {
			return err
		}
		if !status.Locked {
			fmt.Fprintln(stdout, "The vault is already unlocked.")
			return nil
		}
		password, err := readSecret("Master password: ")
		if err != nil {
			return err
		}
		return vaultDone(stdout, "Vault unlocked.", vaultRequest(ctx, http.MethodPost, "/unlock", map[string]string{"password": password}, nil))
	case args[0] == "delete" && len(args) == 2:
		return vaultDone(stdout, "Deleted "+args[1]+".", vaultRequest(ctx, http.MethodDelete, "/keys?key="+url.QueryEscape(args[1]), nil, nil))
	case args[0] == "password" && (len(args) == 1 || len(args) == 2 && args[1] == "--remove"):
		return vaultPassword(ctx, stdout, len(args) == 2)
	case args[0] == "export" && len(args) == 2:
		return vaultExport(ctx, stdout, args[1])
	case args[0] == "import" && len(args) == 2:
		return vaultImport(ctx, stdout, args[1])
	}
	return errors.New(vaultUsage)
}

func printVaultStatus(stdout io.Writer, status serverruntime.VaultStatus) {
	if !status.Available {
		fmt.Fprintf(stdout, "Vault unavailable: %s\n", status.Error)
		return
	}
	state := "unlocked"
	if status.Locked {
		state = "locked"
	}
	mode := "key file (no master password)"
	if status.Password {
		mode = "master password"
	}
	fmt.Fprintf(stdout, "Vault: %s, %s\n", state, mode)
	if status.Locked {
		return
	}
	if len(status.Keys) == 0 {
		fmt.Fprintln(stdout, "No stored secrets.")
		return
	}
	for _, key := range status.Keys {
		fmt.Fprintf(stdout, "  %s", key)
		if address := status.Addresses[key]; address != "" {
			fmt.Fprintf(stdout, "  -> %s", address)
		}
		fmt.Fprintln(stdout)
	}
	for _, name := range slices.Sorted(maps.Keys(status.Problems)) {
		fmt.Fprintf(stdout, "%s: %s\n", name, status.Problems[name])
	}
}

// availableVault returns the state of the vault, or why there is none to use;
// commands call it before asking for a password.
func availableVault(ctx context.Context) (serverruntime.VaultStatus, error) {
	var status serverruntime.VaultStatus
	if err := vaultRequest(ctx, http.MethodGet, "", nil, &status); err != nil {
		return status, err
	}
	if !status.Available {
		return status, fmt.Errorf("vault unavailable: %s", status.Error)
	}
	return status, nil
}

// passwordVault is availableVault for commands that need the master password.
func passwordVault(ctx context.Context) error {
	status, err := availableVault(ctx)
	if err == nil && !status.Password {
		err = vault.ErrNoPassword
	}
	return err
}

func vaultPassword(ctx context.Context, stdout io.Writer, remove bool) error {
	status, err := availableVault(ctx)
	if err != nil {
		return err
	}
	if status.Locked {
		return errors.New("the vault is locked; unlock it with: solomon vault unlock")
	}
	body := map[string]any{}
	if status.Password {
		current, err := readSecret("Current master password: ")
		if err != nil {
			return err
		}
		body["current"] = current
	} else if remove {
		return errors.New("the vault has no master password")
	}
	if !remove {
		next, err := readNewSecret("New master password: ")
		if err != nil {
			return err
		}
		body["next"] = next
	}
	authorized, err := authorizeInTerminal(ctx)
	if err != nil {
		return err
	}
	if authorized {
		body["authorized"] = true
	} else {
		fmt.Fprintln(stdout, "Confirm the administrator prompt to authorize the change.")
	}
	message := "Master password set."
	if remove {
		message = "Master password removed."
	}
	return vaultDone(stdout, message, vaultRequest(ctx, http.MethodPost, "/password", body, nil))
}

func vaultExport(ctx context.Context, stdout io.Writer, path string) error {
	if err := passwordVault(ctx); err != nil {
		return err
	}
	master, err := readSecret("Master password: ")
	if err != nil {
		return err
	}
	backup, err := readNewSecret("Backup password: ")
	if err != nil {
		return err
	}
	var result struct {
		Data []byte `json:"data"`
	}
	if err := vaultRequest(ctx, http.MethodPost, "/export", map[string]string{"master": master, "backup": backup}, &result); err != nil {
		return err
	}
	if err := os.WriteFile(path, result.Data, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Encrypted backup written to %s.\n", path)
	return nil
}

func vaultImport(ctx context.Context, stdout io.Writer, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := passwordVault(ctx); err != nil {
		return err
	}
	master, err := readSecret("Master password: ")
	if err != nil {
		return err
	}
	backup, err := readSecret("Backup password: ")
	if err != nil {
		return err
	}
	body := map[string]any{"master": master, "backup": backup, "data": data}
	return vaultDone(stdout, "Backup imported.", vaultRequest(ctx, http.MethodPost, "/import", body, nil))
}

// authorizeInTerminal has an administrator authorize the change with sudo or
// doas, and reports whether that happened: Windows, and systems without them,
// ask with a graphical prompt instead.
func authorizeInTerminal(ctx context.Context) (bool, error) {
	if runtime.GOOS == "windows" {
		return false, nil
	}
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return false, fmt.Errorf("solomonh is not installed: %w", err)
	}
	line, err := agentpermissions.RootCommand(helper, "vault", "authorize", strconv.Itoa(os.Getuid()))
	if errors.Is(err, agentpermissions.ErrNoRootTool) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fmt.Fprintln(os.Stderr, "An administrator must authorize the change.")
	command := childproc.CommandContext(ctx, line[0], line[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return false, fmt.Errorf("administrator authorization failed: %w", err)
	}
	return true, nil
}

func vaultDone(stdout io.Writer, message string, err error) error {
	if err == nil {
		fmt.Fprintln(stdout, message)
	}
	return err
}

func readSecret(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	value, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(value), nil
}

func readNewSecret(prompt string) (string, error) {
	first, err := readSecret(prompt)
	if err != nil {
		return "", err
	}
	if first == "" {
		return "", errors.New("the password cannot be empty")
	}
	second, err := readSecret("Repeat: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the passwords do not match")
	}
	return first, nil
}

func vaultRequest(ctx context.Context, method, path string, body, result any) error {
	state, err := serverruntime.LoadRunningState(ctx)
	if err != nil {
		return fmt.Errorf("the vault is managed through the Solomon daemon; start it with: solomon server start (%w)", err)
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(state.URL, "/")+"/__solomon/vault"+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 4 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &failure) == nil && failure.Error != "" {
			return errors.New(failure.Error)
		}
		return fmt.Errorf("vault: %s", response.Status)
	}
	if result != nil {
		return json.Unmarshal(data, result)
	}
	return nil
}
