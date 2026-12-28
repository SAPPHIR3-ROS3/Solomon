package stream

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/transport"
	"github.com/openai/openai-go/v2/option"
)

const (
	streamErrorPrefix = "received error while streaming: "
	observedHeadBytes = 2048
	observedTailBytes = 32
)

var doneMarkerRe = regexp.MustCompile(`(?:^|\n)data: ?\[DONE\]`)

// responseObserver watches the raw body, because the SDK hides the end marker
// and silently ignores answers that are not event streams.
type responseObserver struct {
	attached    bool
	contentType string
	head        []byte
	tail        []byte
	done        bool
}

func (o *responseObserver) option() option.RequestOption {
	return option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
		response, err := next(req)
		if err != nil || response == nil || response.Body == nil || response.StatusCode >= 300 {
			return response, err
		}
		o.attached = true
		o.contentType, _, _ = mime.ParseMediaType(response.Header.Get("Content-Type"))
		response.Body = &observedBody{ReadCloser: response.Body, observer: o}
		return response, nil
	})
}

type observedBody struct {
	io.ReadCloser
	observer *responseObserver
}

func (b *observedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.observer.observe(p[:n])
	return n, err
}

func (o *responseObserver) observe(data []byte) {
	if missing := observedHeadBytes - len(o.head); missing > 0 {
		o.head = append(o.head, data[:min(missing, len(data))]...)
	}
	if o.done {
		return
	}
	window := append(o.tail, data...)
	o.done = doneMarkerRe.Match(window)
	o.tail = append([]byte(nil), window[max(0, len(window)-observedTailBytes):]...)
}

// verdict turns an answer that ended wrongly into an error. The OpenAI protocol
// closes a complete answer with a finish reason, usage or the end marker.
func (o *responseObserver) verdict(err error, chunks int, closed bool) error {
	if err != nil {
		if payload, found := strings.CutPrefix(err.Error(), streamErrorPrefix); found {
			return transport.NewPayloadError(err.Error(), payload)
		}
		var syntax *json.SyntaxError
		var mismatch *json.UnmarshalTypeError
		if errors.As(err, &syntax) || errors.As(err, &mismatch) {
			return &transport.StreamError{Message: "the provider sent a malformed answer: " + err.Error(), Err: err}
		}
		return err
	}
	if closed || !o.attached || o.done {
		return nil
	}
	if chunks > 0 {
		return &transport.StreamError{Message: "the connection closed before the end of the answer", Err: io.ErrUnexpectedEOF}
	}
	body := strings.TrimSpace(string(o.head))
	if body == "" {
		return &transport.StreamError{Message: "the provider closed the connection without an answer", Err: io.ErrUnexpectedEOF}
	}
	var failure struct {
		Error json.RawMessage `json:"error"`
	}
	valid := json.Unmarshal([]byte(body), &failure) == nil
	if valid && len(failure.Error) > 0 && string(failure.Error) != "null" {
		return transport.NewPayloadError(streamErrorPrefix+string(failure.Error), string(failure.Error))
	}
	kind := o.contentType
	if kind == "" {
		kind = "unknown content"
	}
	return &transport.StreamError{Message: fmt.Sprintf("the provider answered with %s instead of a stream", kind), Permanent: valid}
}
