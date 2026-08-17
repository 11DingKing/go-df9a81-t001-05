package exitcode

import (
	"context"
	"errors"
	"testing"

	"github.com/eucapacity/realloc/internal/apperr"
)

func TestClassify_NilIsSuccess(t *testing.T) {
	if got := Classify(nil); got != Success {
		t.Errorf("Classify(nil) = %d, want %d", got, Success)
	}
}

func TestClassify_InputError(t *testing.T) {
	err := apperr.NewInput("INPUT_X", "bad input", errors.New("cause"))
	if got := Classify(err); got != InputError {
		t.Errorf("Classify(input) = %d, want %d", got, InputError)
	}
}

func TestClassify_InternalError(t *testing.T) {
	err := apperr.NewInternal("INTERNAL_X", "boom", errors.New("cause"))
	if got := Classify(err); got != InternalError {
		t.Errorf("Classify(internal) = %d, want %d", got, InternalError)
	}
}

func TestClassify_ContextCanceled(t *testing.T) {
	if got := Classify(context.Canceled); got != InternalError {
		t.Errorf("Classify(context.Canceled) = %d, want %d", got, InternalError)
	}
	if got := Classify(context.DeadlineExceeded); got != InternalError {
		t.Errorf("Classify(context.DeadlineExceeded) = %d, want %d", got, InternalError)
	}
}

func TestClassify_WrappedInput(t *testing.T) {
	inner := apperr.NewInput("INPUT_X", "bad", nil)
	wrapped := errors.Join(errors.New("outer"), inner)
	if got := Classify(wrapped); got != InputError {
		t.Errorf("Classify(wrapped input) = %d, want %d", got, InputError)
	}
}

func TestDescribe(t *testing.T) {
	for code, want := range map[int]string{
		Success: "success", InputError: "input error", InternalError: "internal error", 99: "unknown",
	} {
		if got := Describe(code); got != want {
			t.Errorf("Describe(%d) = %q, want %q", code, got, want)
		}
	}
}
