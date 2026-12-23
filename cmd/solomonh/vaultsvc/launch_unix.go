//go:build linux || darwin

package vaultsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

const imageName = "solomon"

// startTimeout bounds the time from fork to exec of a daemon.
const startTimeout = 30 * time.Second

type daemon struct {
	// identity is the start time: with the PID it names one process.
	identity string
	uid      uint32
	digest   string
	// unsigned: started without hardening by the local test helper.
	unsigned bool
}

type daemonRecord struct {
	PID      uint32 `json:"pid"`
	Identity string `json:"identity"`
	UID      uint32 `json:"uid"`
	Digest   string `json:"digest"`
	// Unsigned daemons were started without hardening; a release helper does
	// not adopt them.
	Unsigned bool `json:"unsigned,omitempty"`
}

// image is the file a daemon runs from.
func (l *Launcher) image(digest string, unsigned bool) string {
	if unsigned {
		return filepath.Join(l.Root, digest, imageName)
	}
	return filepath.Join(l.Root, digest, childproc.HardenedDir, imageName)
}

// Caller returns the user of a daemon this launcher started, if pid is one.
func (l *Launcher) Caller(pid uint32) (string, bool) {
	l.mu.Lock()
	current := l.daemons[pid]
	l.mu.Unlock()
	if current == nil {
		return "", false
	}
	if err := l.verify(int(pid), current); err != nil {
		log.Printf("daemon %d refused: %v", pid, err)
		return "", false
	}
	return strconv.FormatUint(uint64(current.uid), 10), true
}

// verify checks that pid is still the process that was started, still runs
// the protected copy, and is closed to the other processes of its user.
func (l *Launcher) verify(pid int, current *daemon) error {
	if identity := processidentity.Read(pid); identity == "" || identity != current.identity {
		return errors.New("the process has ended")
	}
	image, err := processImage(pid)
	if err != nil {
		return err
	}
	if want := l.image(current.digest, current.unsigned); image != want {
		return fmt.Errorf("it runs %s, not %s", image, want)
	}
	owner, err := processOwner(pid)
	if err != nil {
		return err
	}
	if owner != current.uid {
		return fmt.Errorf("it belongs to user %d, not %d", owner, current.uid)
	}
	if current.unsigned {
		return nil
	}
	return hardened(pid, current.uid)
}

// Launch starts the daemon described by request as the user of client. files
// are the daemon binary and its log, opened by that user.
func (l *Launcher) Launch(ctx context.Context, client peercred.Peer, files []*os.File, request *vault.Launch) (int, error) {
	if request == nil || !filepath.IsAbs(request.Executable) || len(files) != 2 {
		return 0, &vault.Error{Code: vault.CodeInvalid, Message: "launch needs an absolute executable path, the executable and the log"}
	}
	for _, file := range files {
		// Only plain files: a socket as log could speak for the daemon.
		if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
			return 0, &vault.Error{Code: vault.CodeInvalid, Message: "launch needs regular files"}
		}
	}
	account, err := clientAccount(client)
	if err != nil {
		return 0, err
	}
	l.launching.Lock()
	defer l.launching.Unlock()
	digest, err := l.install(ctx, files[0], request.Version)
	if err != nil {
		return 0, err
	}
	image := l.image(digest, l.Unsigned)
	pid, err := l.start(ctx, client, files[1], digest, daemonSpec{
		Account: account,
		Umask:   request.Umask & 0o777,
		Dir:     request.Dir,
		Image:   image,
		Args:    append([]string{image}, request.Args...),
		// The daemon runs from the protected copy; SOLOMON_BINARY keeps updates
		// and restarts on the user's installed binary unless already set.
		Env: loaderSafe(image, uniqueEnv(slices.Concat([]string{"SOLOMON_BINARY=" + request.Executable}, request.Env))),
	})
	if err != nil {
		return 0, fmt.Errorf("start the Solomon daemon: %w", err)
	}
	l.cleanupLocked()
	return pid, nil
}

// start runs the daemon through ExecDaemon and registers it. l.mu is held
// until then, so the first request of the daemon finds it registered.
func (l *Launcher) start(ctx context.Context, client peercred.Peer, output *os.File, digest string, spec daemonSpec) (int, error) {
	data, err := json.Marshal(spec)
	if err != nil {
		return 0, err
	}
	specReader, specWriter, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer specWriter.Close()
	statusReader, statusWriter, err := os.Pipe()
	if err != nil {
		_ = specReader.Close()
		return 0, err
	}
	defer statusReader.Close()
	command, err := startCommand(client, func(name string, args ...string) *exec.Cmd {
		command := exec.Command(name, args...)
		command.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
		command.Dir = "/"
		command.Stdout, command.Stderr = output, output
		command.ExtraFiles = []*os.File{specReader, statusWriter}
		return command
	})
	_ = specReader.Close()
	_ = statusWriter.Close()
	if err != nil {
		return 0, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = command.Process.Kill() })
	defer stop()
	_, err = specWriter.Write(data)
	err = errors.Join(err, specWriter.Close())
	// Closed by a successful exec; otherwise it carries the reason.
	failed, readErr := io.ReadAll(io.LimitReader(statusReader, 4096))
	if err == nil && len(failed) > 0 {
		err = errors.New(string(failed))
	}
	pid := command.Process.Pid
	current := &daemon{identity: processidentity.Read(pid), uid: spec.Account.UID, digest: digest, unsigned: l.Unsigned}
	if err = errors.Join(err, readErr, ctx.Err()); err == nil {
		err = l.verify(pid, current)
	}
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return 0, err
	}
	l.daemons[uint32(pid)] = current
	l.recordLocked()
	go func() { _ = command.Wait(); l.ended(uint32(pid)) }()
	return pid, nil
}

func (l *Launcher) ended(pid uint32) {
	l.mu.Lock()
	delete(l.daemons, pid)
	l.recordLocked()
	l.mu.Unlock()
	l.launching.Lock()
	l.cleanupLocked()
	l.launching.Unlock()
}

// recordLocked writes the running daemons to disk. The caller holds l.mu. A
// failure only means a later service cannot recognize them.
func (l *Launcher) recordLocked() {
	records := []daemonRecord{}
	for pid, current := range l.daemons {
		records = append(records, daemonRecord{PID: pid, Identity: current.identity, UID: current.uid, Digest: current.digest, Unsigned: current.unsigned})
	}
	if err := l.writeRecords(records); err != nil {
		log.Printf("record running daemons: %v", err)
	}
}

// adopt takes back the daemons an earlier run of the service started.
func (l *Launcher) adopt() {
	data, err := os.ReadFile(filepath.Join(l.Root, recordName))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("read running daemons: %v", err)
		}
		return
	}
	var records []daemonRecord
	if err := json.Unmarshal(data, &records); err != nil {
		log.Printf("read running daemons: %v", err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, record := range records {
		if record.Unsigned && !l.Unsigned {
			continue
		}
		current := &daemon{identity: record.Identity, uid: record.UID, digest: record.Digest, unsigned: record.Unsigned}
		if err := l.verify(int(record.PID), current); err != nil {
			log.Printf("daemon %d not recognized: %v", record.PID, err)
			continue
		}
		l.daemons[record.PID] = current
		go func() {
			// Not a child of this process: only its identity tells its end.
			for processidentity.Read(int(record.PID)) == record.Identity {
				time.Sleep(time.Second)
			}
			l.ended(record.PID)
		}()
	}
}

// ensureDir creates a directory that everybody can read and only root change.
func ensureDir(dir string) error {
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || stat.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is not a protected directory", dir)
	}
	return nil
}

// uniqueEnv keeps the last value of each variable.
func uniqueEnv(env []string) []string {
	var unique []string
	seen := map[string]bool{}
	for _, entry := range slices.Backward(env) {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || name == "" || seen[name] || strings.ContainsRune(entry, 0) {
			continue
		}
		seen[name] = true
		unique = append(unique, entry)
	}
	slices.Reverse(unique)
	return unique
}
