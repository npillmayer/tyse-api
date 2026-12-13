package compose

import (
	"errors"
	"fmt"

	"github.com/npillmayer/pagelayout/content"
)

var (
	// ErrInvalidContent indicates invalid, uncovered or foreign content.
	ErrInvalidContent = errors.New("invalid extension content")
	// ErrInvalidRequest indicates a missing context, unsupported policy or
	// dimensions that are negative or nonfinite.
	ErrInvalidRequest = errors.New("invalid extension request")
	// ErrClosedService indicates a nil, zero or closed LayoutService or Execution.
	ErrClosedService = errors.New("extension layout service is closed")
	// ErrServiceBusy indicates use of an active executor or reserved service.
	ErrServiceBusy = errors.New("extension layout service is in use")
	// ErrExpiredInvocation reports use of a scoped service after its callback returns.
	ErrExpiredInvocation = errors.New("extension invocation has expired")
	// ErrUnadmittedContent reports a value outside the current callback's inputs and results.
	ErrUnadmittedContent = errors.New("content is outside this extension invocation")
	// ErrInvalidExtensionOutput reports an invalid result from a callback.
	ErrInvalidExtensionOutput = errors.New("invalid extension output")
)

// Error identifies a failed operation and its source root when available.
// Err preserves the original cause, including preparation/backend errors,
// cancellation, fitting interruption and work limits. Use errors.Is/As.
type Error struct {
	Op   string
	Root content.Box
	Err  error
}

// Error reports the operation and its cause.
func (e *Error) Error() string { return fmt.Sprintf("extension %s: %v", e.Op, e.Err) }

// Unwrap returns the underlying error, including any joined cleanup errors.
func (e *Error) Unwrap() error { return e.Err }

func failure(op string, root content.Box, err error) error {
	return &Error{Op: op, Root: root, Err: err}
}
