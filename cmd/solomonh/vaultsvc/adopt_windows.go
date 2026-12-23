//go:build windows

package vaultsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// recordName lists the running daemons, so a restarted service (update,
// reinstall) still recognizes them. It lives in the protected daemon
// directory, which only administrators and SYSTEM can write.
const recordName = ".daemons.json"

type daemonRecord struct {
	PID uint32 `json:"pid"`
	// Created is the process creation time: with the PID it names one process.
	Created int64  `json:"created"`
	SID     string `json:"sid"`
	Digest  string `json:"digest"`
	// Unsigned daemons were started without hardening; a release helper does
	// not adopt them.
	Unsigned bool `json:"unsigned,omitempty"`
}

// recordLocked writes the running daemons to disk. The caller holds l.mu. A
// failure only means a later service cannot recognize them.
func (l *Launcher) recordLocked() {
	records := []daemonRecord{}
	for pid, current := range l.daemons {
		created, err := processCreated(current.process)
		if err != nil {
			log.Printf("record daemon %d: %v", pid, err)
			continue
		}
		records = append(records, daemonRecord{PID: pid, Created: created, SID: current.sid, Digest: current.digest, Unsigned: l.Unsigned || current.unsigned})
	}
	if err := l.writeRecords(records); err != nil {
		log.Printf("record running daemons: %v", err)
	}
}

func (l *Launcher) writeRecords(records []daemonRecord) error {
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	stage, err := os.CreateTemp(l.Root, ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	_, err = stage.Write(data)
	if err = errors.Join(err, stage.Close()); err != nil {
		return err
	}
	return os.Rename(stage.Name(), filepath.Join(l.Root, recordName))
}

// adopt takes back the daemons an earlier run of the service started.
func (l *Launcher) adopt() {
	data, err := os.ReadFile(filepath.Join(l.Root, recordName))
	if err != nil {
		if !os.IsNotExist(err) {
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
		process, err := l.open(record)
		if err != nil {
			log.Printf("daemon %d not recognized: %v", record.PID, err)
			continue
		}
		l.daemons[record.PID] = &daemon{process: process, sid: record.SID, digest: record.Digest, unsigned: record.Unsigned}
		go l.watch(record.PID, process)
	}
}

// open returns a handle to the recorded process if it is still the same one.
func (l *Launcher) open(record daemonRecord) (windows.Handle, error) {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, record.PID)
	if err != nil {
		return 0, err
	}
	if err := l.verify(process, record); err != nil {
		_ = windows.CloseHandle(process)
		return 0, err
	}
	return process, nil
}

func (l *Launcher) verify(process windows.Handle, record daemonRecord) error {
	created, err := processCreated(process)
	if err != nil {
		return err
	}
	if created != record.Created {
		return errors.New("the process ID was reused")
	}
	if event, err := windows.WaitForSingleObject(process, 0); err != nil || event != uint32(windows.WAIT_TIMEOUT) {
		return errors.New("the process has ended")
	}
	image, err := processImage(process)
	if err != nil {
		return err
	}
	if want := filepath.Join(l.Root, record.Digest, "solomon.exe"); !strings.EqualFold(image, want) {
		return fmt.Errorf("it runs %s, not %s", image, want)
	}
	user, err := processUser(process)
	if err != nil {
		return err
	}
	if user != record.SID {
		return fmt.Errorf("it belongs to %s, not %s", user, record.SID)
	}
	return nil
}

func processCreated(process windows.Handle) (int64, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return 0, err
	}
	return created.Nanoseconds(), nil
}

func processImage(process windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

func processUser(process windows.Handle) (string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}
