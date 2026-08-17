// Package apperr provides the typed errors used across the planner so that the
// CLI layer can map failures to stable, schedulable exit codes.
package apperr

import (
	"errors"
	"fmt"
)

// Kind classifies a failure into one of the categories the scheduler acts on.
type Kind int

const (
	// KindInput denotes invalid user input: malformed TSV, missing energy or
	// subsidy values, negative capacity, duplicate bases, bad CLI parameters.
	KindInput Kind = iota
	// KindInternal denotes a runtime or computation failure that is not caused
	// by user input, including I/O write failures and context cancellation.
	KindInternal
)

// Error is a typed error carrying a classification kind, a short machine code
// and a human-readable message. It preserves the causing error via Unwrap.
type Error struct {
	Kind Kind
	Code string // short machine-readable code, e.g. "INPUT_DUPLICATE_BASE"
	Msg  string
	err  error
}

// NewInput returns an input-classified error.
func NewInput(code, msg string, cause error) *Error {
	return &Error{Kind: KindInput, Code: code, Msg: msg, err: cause}
}

// NewInternal returns an internal-classified error.
func NewInternal(code, msg string, cause error) *Error {
	return &Error{Kind: KindInternal, Code: code, Msg: msg, err: cause}
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Msg, e.err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Msg)
}

// Unwrap allows errors.Is and errors.As to reach the underlying cause.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

// IsInput reports whether err is an input-classified failure.
func IsInput(err error) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind == KindInput
	}
	return false
}

// IsInternal reports whether err is an internal-classified failure.
func IsInternal(err error) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind == KindInternal
	}
	return false
}

// CodeOf returns the short code of a typed error, or empty string if none.
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
