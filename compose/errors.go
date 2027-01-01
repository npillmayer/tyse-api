package compose

import (
	"errors"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

var (
	// ErrInvalidContent indicates invalid or uncovered material, a missing
	// matching preparation, or a content kind the operation cannot accept.
	ErrInvalidContent = errors.New("invalid extension content")
	// ErrInvalidRequest includes missing contexts, unsupported policies,
	// invalid dimensions and use of a service without text preparation
	// support as [ExecutionConfig.TextService].
	ErrInvalidRequest = errors.New("invalid extension request")
	// ErrClosedService indicates a nil, zero or closed LayoutService or Execution.
	ErrClosedService = errors.New("extension layout service is closed")
	// ErrServiceBusy indicates reentry or use of a reserved service.
	// Inside a callback use the services on the request.
	ErrServiceBusy = errors.New("extension layout service is in use")
	// ErrExpiredInvocation reports use of a scoped service after its callback returns.
	ErrExpiredInvocation = errors.New("extension invocation has expired")
	// ErrUnadmittedContent reports a value outside the inputs and results
	// allowed for this call. Matching source identities alone are insufficient.
	ErrUnadmittedContent = errors.New("content is outside this extension invocation")
	// ErrInvalidExtensionOutput reports an invalid result from a callback.
	ErrInvalidExtensionOutput = errors.New("invalid extension output")
)

// Error identifies a failed operation and its source root when available.
// Use [errors.Is] to check a cause and [errors.As] to recover context.
// A callback failure can also carry a *layout.ExtensionError identifying
// the capability and operation. Cleanup errors can accompany the cause.
type Error struct {
	Op   string      // operation that failed
	Root content.Box // zero when no source root is available
	Err  error       // underlying cause or joined errors
}

// Error reports the operation and its cause.
func (e *Error) Error() string { return fmt.Sprintf("extension %s: %v", e.Op, e.Err) }

// Unwrap returns the underlying error, including any joined cleanup errors.
func (e *Error) Unwrap() error { return e.Err }

func failure(op string, root content.Box, err error) error {
	return &Error{Op: op, Root: root, Err: err}
}

// TrialSlot reports the original zero-based input slot if an authored
// formatter's first failure occurred while measuring or laying out an
// admitted child. Pass the [layout.ExtensionError] recovered with [errors.As].
// TrialSlot returns -1, false when the failure has no known child.
func TrialSlot(failure *layout.ExtensionError) (int, bool) {
	// A nested or joined error can belong to a different invocation.
	if failure != nil {
		if detail, ok := failure.Err.(*trialChildFailure); ok && detail.key == failure.Capability {
			return detail.slot, true
		}
	}
	return -1, false
}

type trialChildFailure struct {
	key   layout.Capability
	slot  int
	cause error
}

func (e *trialChildFailure) Error() string { return e.cause.Error() }
func (e *trialChildFailure) Unwrap() error { return e.cause }
