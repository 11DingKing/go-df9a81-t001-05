package apperr

import (
	"errors"
	"testing"
)

func TestNewInputClassification(t *testing.T) {
	err := NewInput("INPUT_TEST", "msg", nil)
	if !IsInput(err) {
		t.Error("IsInput should be true for NewInput")
	}
	if IsInternal(err) {
		t.Error("IsInternal should be false for NewInput")
	}
	if CodeOf(err) != "INPUT_TEST" {
		t.Errorf("CodeOf = %q, want INPUT_TEST", CodeOf(err))
	}
}

func TestNewInternalClassification(t *testing.T) {
	cause := errors.New("root cause")
	err := NewInternal("INTERNAL_TEST", "msg", cause)
	if !IsInternal(err) {
		t.Error("IsInternal should be true for NewInternal")
	}
	if IsInput(err) {
		t.Error("IsInput should be false for NewInternal")
	}
	if CodeOf(err) != "INTERNAL_TEST" {
		t.Errorf("CodeOf = %q, want INTERNAL_TEST", CodeOf(err))
	}
}

func TestErrorUnwrap(t *testing.T) {
	cause := errors.New("root")
	err := NewInput("INPUT_TEST", "msg", cause)
	if !errors.Is(err, cause) {
		t.Error("errors.Is should reach the wrapped cause")
	}
}

func TestErrorFormatting(t *testing.T) {
	if e := (*Error)(nil); e.Error() != "" {
		t.Error("nil Error should format as empty string")
	}
	err := NewInternal("INTERNAL_TEST", "boom", errors.New("cause"))
	if got := err.Error(); got != "INTERNAL_TEST: boom: cause" {
		t.Errorf("format = %q, want %q", got, "INTERNAL_TEST: boom: cause")
	}
	noCause := NewInput("INPUT_TEST", "msg", nil)
	if got := noCause.Error(); got != "INPUT_TEST: msg" {
		t.Errorf("format = %q, want %q", got, "INPUT_TEST: msg")
	}
}

func TestIsInputPlainError(t *testing.T) {
	if IsInput(errors.New("plain")) {
		t.Error("plain error should not be classified as input")
	}
	if CodeOf(errors.New("plain")) != "" {
		t.Error("plain error should have empty code")
	}
}
