// Package responselimit captures a synchronous handler's response without
// touching the network. The caller decides which headers to seed, checks for
// overflow after the handler returns, and chooses what to send to the client.
package responselimit

import (
	"errors"
	"net/http"

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
)

var (
	// ErrInvalidPolicy identifies an invalid response body limit.
	ErrInvalidPolicy = errors.New("responselimit: invalid policy")
	// ErrResponseTooLarge identifies a write that would exceed the body limit.
	ErrResponseTooLarge = errors.New("responselimit: response too large")
)

// ConfigError identifies the invalid configuration field without its value.
type ConfigError struct {
	// Field names the rejected setting.
	Field string
}

// Error reports the invalid setting.
func (e *ConfigError) Error() string { return "responselimit: invalid " + e.Field }

// Unwrap exposes ErrInvalidPolicy for errors.Is.
func (e *ConfigError) Unwrap() error { return ErrInvalidPolicy }

// Buffer is a single-request http.ResponseWriter for non-streaming handlers.
// It has no underlying writer and does not support upgrades or flushing.
// Do not copy a Buffer after first use or access it concurrently. The zero
// value has a writable header and rejects all nonempty body writes.
type Buffer struct {
	header     http.Header
	status     int
	body       []byte
	maxBytes   int
	overflowed bool
}

// New returns an empty buffer with a body limit of 1 byte to 16 MiB inclusive,
// or a *ConfigError outside that range. As with deadline.TimeoutPolicy, the
// limit bounds payload bytes, not headers or total memory use.
func New(maxBytes int64) (*Buffer, error) {
	if maxBytes < 1 || maxBytes > 16<<20 {
		return nil, &ConfigError{Field: "maximum bytes"}
	}
	return &Buffer{maxBytes: int(maxBytes)}, nil
}

// Header returns the live, request-local map. Changes remain visible after
// WriteHeader and Write; this capture does not freeze or send headers.
func (b *Buffer) Header() http.Header {
	if b.header == nil {
		b.header = make(http.Header)
	}
	return b.header
}

// WriteHeader records only the first status, including a 1xx code. This is
// a single-response capture, not a relay for informational responses.
// Codes outside 100 through 999 panic as in the other buffered writers.
func (b *Buffer) WriteHeader(status int) {
	httpx.CheckWriteHeaderCode(status)
	if b.status == 0 {
		b.status = status
	}
}

// Write selects 200 if no status was written, even for empty or rejected
// writes. A chunk that would exceed the limit returns (0, ErrResponseTooLarge)
// without retaining any of it. Later chunks that fit are still accepted.
func (b *Buffer) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	if len(p) > b.maxBytes-len(b.body) {
		b.overflowed = true
		return 0, ErrResponseTooLarge
	}
	// Plain append can grow the retained allocation past the configured limit.
	if size := len(b.body) + len(p); size > cap(b.body) {
		capacity := min(b.maxBytes, max(size, 2*cap(b.body)))
		body := make([]byte, len(b.body), capacity)
		copy(body, b.body)
		b.body = body
	}
	b.body = append(b.body, p...)
	return len(p), nil
}

// Status returns the recorded status or 200 if nothing has been written.
func (b *Buffer) Status() int {
	if b.status == 0 {
		return http.StatusOK
	}
	return b.status
}

// Bytes returns a borrowed, read-only view of accepted body bytes. Check
// Overflowed before using it as a complete response.
func (b *Buffer) Bytes() []byte {
	return b.body[:len(b.body):len(b.body)]
}

// Overflowed reports whether any write exceeded the limit, even if a later
// write succeeded or the handler ignored a write error.
func (b *Buffer) Overflowed() bool { return b.overflowed }
