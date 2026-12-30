package console

import (
	"bufio"
	"context"
	"errors"
	"io"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
)

const cancelTimeout = 5 * time.Second

var ErrInterrupted = errors.New("interrupted")

type Terminal struct {
	In        io.Reader
	Out       io.Writer
	Event     func(cievents.Event)
	Report    func(Report) error
	Summary   func(Summary)
	CloseLine func()
	Secret    secretrequest.Asker
}

type line struct {
	text string
	end  bool
}

// Run executes a command in the daemon and connects it to this terminal.
func Run(ctx context.Context, request Request, terminal Terminal) error {
	connection, err := daemon.Dial(ctx, Path)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.WriteJSON(message{Type: typeStart, Request: &request}); err != nil {
		return err
	}
	messages := make(chan message)
	failed := make(chan error, 1)
	stopped := make(chan struct{})
	defer close(stopped)
	go func() {
		for {
			var received message
			if err := connection.ReadJSON(&received); err != nil {
				failed <- err
				return
			}
			select {
			case messages <- received:
			case <-stopped:
				return
			}
		}
	}()
	secrets := newSecretPrompt(ctx, terminal)
	defer secrets.stop()
	typed, wanted := make(chan line), make(chan struct{}, 1)
	go readLines(terminal.In, typed, wanted, stopped)
	var waiting chan line
	question := 0
	reading := false
	interrupted := ctx.Done()
	var expired <-chan time.Time
	var reportErr error
	for {
		select {
		case <-interrupted:
			interrupted = nil
			expired = time.After(cancelTimeout)
			if err := connection.WriteJSON(message{Type: typeCancel}); err != nil {
				return ErrInterrupted
			}
		case <-expired:
			return ErrInterrupted
		case <-failed:
			if ctx.Err() != nil {
				return ErrInterrupted
			}
			return errors.New("the Solomon daemon stopped before the command finished")
		case answer := <-waiting:
			waiting, reading = nil, false
			if secrets.next() {
				continue
			}
			if err := connection.WriteJSON(message{Type: typeAnswer, ID: question, Text: answer.text, End: answer.end}); err != nil {
				return err
			}
		case answer := <-secrets.answers:
			if err := connection.WriteJSON(answer); err != nil {
				return err
			}
		case received := <-messages:
			switch received.Type {
			case typeOutput:
				_, _ = io.WriteString(terminal.Out, received.Text)
			case typeAsk:
				question, waiting = received.ID, typed
				if !reading {
					reading = true
					wanted <- struct{}{}
				}
			case typeSecret:
				if reading {
					waiting = typed
				}
				if terminal.CloseLine != nil {
					terminal.CloseLine()
				}
				secrets.ask(received, reading)
			case typeEvent:
				if terminal.Event != nil {
					terminal.Event(received.Event)
				}
			case typeReport:
				if terminal.Report != nil && received.Report != nil {
					reportErr = terminal.Report(*received.Report)
				}
			case typeMedia:
				if terminal.CloseLine != nil && received.Media != nil && terminalmedia.PreviewsEnabled(terminal.Out) {
					terminal.CloseLine()
					seen := terminalmedia.WriteAttachments(ctx, terminal.Out, received.Media.Attachments)
					terminalmedia.WriteDescriptors(ctx, terminal.Out, received.Media.Descriptors, seen)
				}
			case typeSummary:
				if terminal.Summary != nil && received.Summary != nil {
					terminal.Summary(*received.Summary)
				}
			case typeExit:
				if ctx.Err() != nil {
					return ErrInterrupted
				}
				if received.Code != 0 {
					return &ExitError{Code: received.Code, Message: received.Text}
				}
				return reportErr
			}
		}
	}
}

func readLines(in io.Reader, typed chan<- line, wanted, stopped <-chan struct{}) {
	if in == nil {
		in = eof{}
	}
	reader := bufio.NewReader(in)
	for {
		select {
		case <-wanted:
		case <-stopped:
			return
		}
		text, err := reader.ReadString('\n')
		select {
		case typed <- line{text: text, end: err != nil}:
		case <-stopped:
			return
		}
	}
}

type eof struct{}

func (eof) Read([]byte) (int, error) { return 0, io.EOF }
