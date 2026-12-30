package listener

import (
	"bufio"
	"context"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw/input"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	"golang.org/x/term"
)

type Listener struct {
	onCollectStart func() (line string, ok bool)
	onSubmit       func(question string)
	onDiscard      func()
	onStop         func()
	onPassword     func(context.Context)
	password       bool
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

func New(onCollectStart func() (string, bool), onSubmit func(string), onDiscard func(), onStop func(), onPassword func(context.Context)) *Listener {
	ctx, cancel := context.WithCancel(context.Background())
	return &Listener{
		onCollectStart: onCollectStart,
		onSubmit:       onSubmit,
		onDiscard:      onDiscard,
		onStop:         onStop,
		onPassword:     onPassword,
		ctx:            ctx,
		cancel:         cancel,
	}
}

func (l *Listener) Start() {
	if l == nil || l.onSubmit == nil {
		return
	}
	l.wg.Add(1)
	go l.run()
}

func (l *Listener) Stop() {
	if l == nil {
		return
	}
	l.cancel()
	l.wg.Wait()
}

func (l *Listener) run() {
	defer l.wg.Done()
	in, err := input.OpenTerminal()
	if err != nil {
		return
	}
	if in != os.Stdin {
		defer in.Close()
	}
	fd := int(in.Fd())
	if secureinput.Keyboard.Lock(l.ctx) != nil {
		return
	}
	multiline.FlushStdin()
	restore, err := multiline.EnterCbreakFD(fd)
	secureinput.Keyboard.Unlock()
	if err != nil {
		return
	}
	defer func() {
		_ = secureinput.Keyboard.Lock(context.Background())
		defer secureinput.Keyboard.Unlock()
		if restore != nil {
			restore()
		}
		multiline.EnsureCookedFD(fd)
		multiline.EnsureCookedTTY()
	}()
	rd := bufio.NewReader(in)
	step := func() bool {
		if rd.Buffered() == 0 && !multiline.InputReady(fd, 50*time.Millisecond) {
			return true
		}
		r, _, err := rd.ReadRune()
		if err != nil {
			errno, ok := err.(syscall.Errno)
			return ok && (errno == syscall.EINTR || errno == syscall.EAGAIN)
		}
		if r != '/' {
			return true
		}
		restore()
		restore = nil
		multiline.EnsureCookedFD(fd)
		multiline.EnsureCookedTTY()
		if !l.collectWithEditor() && l.onDiscard != nil {
			l.onDiscard()
		}
		restore, err = multiline.EnterCbreakFD(fd)
		if err != nil {
			return false
		}
		rd = bufio.NewReader(in)
		return true
	}
	for l.ctx.Err() == nil {
		if secureinput.Keyboard.Lock(l.ctx) != nil {
			return
		}
		more := step()
		secureinput.Keyboard.Unlock()
		if l.password {
			l.password = false
			l.onPassword(l.ctx)
		}
		if !more {
			return
		}
	}
}

func (l *Listener) collectWithEditor() bool {
	if l.onCollectStart == nil {
		return false
	}
	line, ok := l.onCollectStart()
	if !ok {
		return false
	}
	return l.handleLine(line)
}

func (l *Listener) handleLine(raw string) bool {
	if strings.TrimSpace(raw) == secretrequest.AnswerCommand && l.onPassword != nil {
		l.password = true
		return true
	}
	q, ok := ParseSubmit(raw)
	if !ok {
		return false
	}
	l.onSubmit(q)
	return true
}

func ParseSubmit(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "/btw") {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(raw, "/btw"))
	if rest == "" {
		return "", false
	}
	return rest, true
}

func Available() bool {
	if f, err := input.OpenTerminal(); err == nil {
		if f != os.Stdin {
			_ = f.Close()
		}
		return true
	}
	return term.IsTerminal(int(os.Stdin.Fd()))
}
