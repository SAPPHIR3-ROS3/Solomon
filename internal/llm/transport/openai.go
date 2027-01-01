package transport

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/openai/openai-go/v3"
)

type openAIError struct {
	message string
	cause   error
}

func (e *openAIError) Error() string { return e.message }

func (e *openAIError) Unwrap() error { return e.cause }

func DescribeOpenAIError(err error) error {
	var answer *openai.Error
	if !errors.As(err, &answer) || answer.Request == nil {
		return err
	}
	return &openAIError{
		message: fmt.Sprintf("%s %q: %d %s %s", answer.Request.Method, answer.Request.URL, answer.StatusCode, http.StatusText(answer.StatusCode), answer.RawJSON()),
		cause:   err,
	}
}
