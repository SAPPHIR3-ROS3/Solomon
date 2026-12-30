package console

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	"github.com/gorilla/websocket"
)

const maxRequestBytes = 16 << 20

// Session is the daemon side of a command started in a terminal.
type Session struct {
	Request    Request
	connection *websocket.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	writing    sync.Mutex
	asking     sync.Mutex
	reading    sync.Mutex
	questions  int
	answers    chan message
	rest       string
	ended      bool
}

func Accept(ctx context.Context, connection *websocket.Conn) (*Session, error) {
	connection.SetReadLimit(maxRequestBytes)
	var start message
	if err := connection.ReadJSON(&start); err != nil {
		return nil, err
	}
	if start.Type != typeStart || start.Request == nil {
		return nil, errors.New("the command request is missing")
	}
	ctx, cancel := context.WithCancel(ctx)
	session := &Session{Request: *start.Request, connection: connection, ctx: ctx, cancel: cancel, answers: make(chan message, 1)}
	go session.receive()
	return session, nil
}

func (s *Session) Context() context.Context { return s.ctx }

func (s *Session) receive() {
	defer s.cancel()
	for {
		var received message
		if err := s.connection.ReadJSON(&received); err != nil {
			return
		}
		switch received.Type {
		case typeCancel:
			s.cancel()
		case typeAnswer:
			select {
			case s.answers <- received:
			case <-s.ctx.Done():
			}
		}
	}
}

func (s *Session) send(value message) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.connection.WriteJSON(value)
}

func (s *Session) Write(data []byte) (int, error) {
	if err := s.send(message{Type: typeOutput, Text: string(data)}); err != nil {
		s.cancel()
		return 0, err
	}
	return len(data), nil
}

// ReadLine asks the terminal for one line.
func (s *Session) ReadLine(ctx context.Context) (string, error) {
	s.asking.Lock()
	defer s.asking.Unlock()
	if s.ended {
		return "", io.EOF
	}
	answer, err := s.ask(ctx, message{Type: typeAsk})
	if err != nil {
		return "", err
	}
	s.ended = answer.End
	if answer.End && answer.Text == "" {
		return "", io.EOF
	}
	return answer.Text, nil
}

func (s *Session) ReadSecret(ctx context.Context, request secretrequest.Request) (*secureinput.Secret, error) {
	defer approvalwait.Begin(ctx)()
	s.asking.Lock()
	defer s.asking.Unlock()
	answer, err := s.ask(ctx, message{Type: typeSecret, Secret: &request})
	switch {
	case err != nil:
		return nil, err
	case answer.Error != "":
		return nil, errors.New(answer.Error)
	case answer.End:
		return nil, secretrequest.ErrDeclined
	}
	return secureinput.New([]byte(answer.Text))
}

func (s *Session) ask(ctx context.Context, question message) (message, error) {
	s.questions++
	question.ID = s.questions
	if err := s.send(question); err != nil {
		return message{}, err
	}
	for {
		select {
		case <-ctx.Done():
			return message{}, ctx.Err()
		case <-s.ctx.Done():
			return message{}, s.ctx.Err()
		case answer := <-s.answers:
			if answer.ID == question.ID {
				return answer, nil
			}
		}
	}
}

func (s *Session) Read(data []byte) (int, error) {
	s.reading.Lock()
	defer s.reading.Unlock()
	if s.rest == "" {
		text, err := s.ReadLine(s.ctx)
		if err != nil {
			return 0, err
		}
		s.rest = text
	}
	count := copy(data, s.rest)
	s.rest = s.rest[count:]
	return count, nil
}

func (s *Session) Emit(event cievents.Event) {
	if s.send(message{Type: typeEvent, Event: event}) != nil {
		s.cancel()
	}
}

func (s *Session) PresentMedia(attachments []images.Attachment, descriptors []mediaartifact.Descriptor) {
	if len(attachments)+len(descriptors) > 0 {
		if err := s.send(message{Type: typeMedia, Media: &media{Attachments: attachments, Descriptors: descriptors}}); err != nil {
			s.cancel()
		}
	}
}

func (s *Session) StreamMode() bool { return true }

func (s *Session) Events() []cievents.Event { return nil }

func (s *Session) FlushReport(meta cievents.ReportMeta, code int, reason, content string, usage any) error {
	return s.send(message{Type: typeReport, Report: &Report{Meta: meta, ExitCode: code, ExitReason: reason, FinalContent: content, Usage: usage}})
}

func (s *Session) Summarize(summary Summary) {
	_ = s.send(message{Type: typeSummary, Summary: &summary})
}

func (s *Session) Exit(err error) {
	code, text := 0, ""
	if err != nil {
		code, _ = cievents.ClassifyExit(err)
		text = err.Error()
	}
	_ = s.send(message{Type: typeExit, Code: code, Text: text})
	s.cancel()
}
