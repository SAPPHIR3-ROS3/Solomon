//go:build windows

package secureinput

import (
	"context"
	"fmt"
	"io"
	"os"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

const keyEvent = 0x0001

type inputRecord struct {
	eventType   uint16
	_           uint16
	keyDown     int32
	repeatCount uint16
	keyCode     uint16
	scanCode    uint16
	character   uint16
	controlKeys uint32
}

var readConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

func openTerminal() (*os.File, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, ErrNoTerminal
	}
	terminal, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, ErrNoTerminal
	}
	return terminal, nil
}

func IsHidden(int) bool { return false }

func Hide(int) (restore func(), err error) { return func() {}, nil }

func readHidden(ctx context.Context, terminal *os.File, prompt string, buffer []byte) (int, error) {
	console := windows.Handle(terminal.Fd())
	var saved uint32
	if err := windows.GetConsoleMode(console, &saved); err != nil {
		return 0, ErrNoTerminal
	}
	screen, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return 0, ErrNoTerminal
	}
	defer screen.Close()
	hidden := saved &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_MOUSE_INPUT | windows.ENABLE_VIRTUAL_TERMINAL_INPUT)
	if err := windows.SetConsoleMode(console, hidden); err != nil {
		return 0, fmt.Errorf("hide terminal input: %w", err)
	}
	defer func() {
		_ = windows.FlushConsoleInputBuffer(console)
		_ = windows.SetConsoleMode(console, saved)
		_, _ = io.WriteString(screen, "\r\n")
	}()
	if err := windows.FlushConsoleInputBuffer(console); err != nil {
		return 0, fmt.Errorf("clear pending input: %w", err)
	}
	if _, err := io.WriteString(screen, prompt); err != nil {
		return 0, err
	}
	units := make([]uint16, 0, maxInput)
	defer func() { clear(units[:cap(units)]) }()
	for {
		if ctx.Err() != nil {
			return 0, context.Cause(ctx)
		}
		event, err := windows.WaitForSingleObject(console, uint32(pollInterval.Milliseconds()))
		if err != nil {
			return 0, fmt.Errorf("read secret: %w", err)
		}
		if event != windows.WAIT_OBJECT_0 {
			continue
		}
		var record inputRecord
		var count uint32
		if ok, _, err := readConsoleInput.Call(uintptr(console), uintptr(unsafe.Pointer(&record)), 1, uintptr(unsafe.Pointer(&count))); ok == 0 {
			return 0, fmt.Errorf("read secret: %w", err)
		}
		altCode := record.keyCode == windows.VK_MENU
		if count == 0 || record.eventType != keyEvent || record.character == 0 || (record.keyDown == 0 && !altCode) {
			continue
		}
		switch record.character {
		case interruptKey, endOfInputKey:
			return 0, ErrCancelled
		case '\r', '\n':
			return encode(units, buffer)
		case '\b':
			units = eraseLast(units)
		default:
			if len(units) == cap(units) {
				return 0, ErrTooLong
			}
			units = append(units, record.character)
		}
	}
}

func eraseLast(units []uint16) []uint16 {
	if len(units) == 0 {
		return units
	}
	last := units[len(units)-1]
	units = units[:len(units)-1]
	if last >= 0xDC00 && last <= 0xDFFF && len(units) > 0 {
		units = units[:len(units)-1]
	}
	return units
}

func encode(units []uint16, buffer []byte) (int, error) {
	length := 0
	for i := 0; i < len(units); i++ {
		character := rune(units[i])
		if utf16.IsSurrogate(character) && i+1 < len(units) {
			i++
			character = utf16.DecodeRune(character, rune(units[i]))
		}
		size := utf8.RuneLen(character)
		if size < 0 {
			character, size = utf8.RuneError, utf8.RuneLen(utf8.RuneError)
		}
		if length+size > len(buffer) {
			return 0, ErrTooLong
		}
		length += utf8.EncodeRune(buffer[length:], character)
	}
	return length, nil
}
