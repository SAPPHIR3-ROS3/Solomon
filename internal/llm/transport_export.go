package llm

import (
	"time"

	"solomon/internal/llm/transport"
)

type ProviderHTTPError = transport.ProviderHTTPError

func NewProviderHTTPError(status int, message string, retryAfter time.Duration) *ProviderHTTPError {
	return transport.NewProviderHTTPError(status, message, retryAfter)
}
