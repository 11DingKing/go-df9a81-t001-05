// Package exitcode defines the stable process exit codes the planner exposes to
// upstream scheduling scripts and provides classification from typed errors.
package exitcode

import (
	"context"
	"errors"

	"github.com/eucapacity/realloc/internal/apperr"
)

const (
	// Success means the report was produced and written.
	Success = 0
	// InputError means the user-supplied input or parameters are invalid; the
	// scheduler should not retry without a fix.
	InputError = 2
	// InternalError means a runtime or computation failure (including context
	// cancellation); the scheduler may retry or alert.
	InternalError = 3
)

// Classify maps an error to a stable exit code. A nil error is success.
// Typed apperr input errors become InputError; everything else (internal
// errors, context cancellation, unexpected failures) becomes InternalError.
func Classify(err error) int {
	if err == nil {
		return Success
	}
	if apperr.IsInput(err) {
		return InputError
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return InternalError
	}
	return InternalError
}

// Describe returns a short label for a code, used in help and diagnostics.
func Describe(code int) string {
	switch code {
	case Success:
		return "success"
	case InputError:
		return "input error"
	case InternalError:
		return "internal error"
	default:
		return "unknown"
	}
}
