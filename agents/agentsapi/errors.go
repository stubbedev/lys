package agentsapi

import (
	"errors"
	"fmt"
)

// Code tells an error apart for a program.
type Code string

// The codes of errors the service answers a request with.
const (
	CodeInvalid  Code = "invalid"
	CodeNotFound Code = "not-found"
	// CodeBusy is a request that must wait for the turn to end.
	CodeBusy Code = "busy"
	// CodeAnswered is an answer to what another client answered first, or to
	// what is no longer asked.
	CodeAnswered Code = "answered"
	// CodeSnapshotNeeded is a cursor whose events are gone.
	CodeSnapshotNeeded Code = "snapshot-needed"
	// CodeVersion is a client and a service of different protocols.
	CodeVersion Code = "version"
	// CodeClosing is a service that is ending.
	CodeClosing  Code = "closing"
	CodeInternal Code = "internal"
)

// The codes of errors a turn ends with, beside CodeInternal.
const (
	CodeModel    Code = "model"
	CodeSignIn   Code = "sign-in"
	CodeTooLarge Code = "too-large"
	CodeLength   Code = "length"
	CodeDeclined Code = "declined"
	CodeLoop     Code = "loop"
	CodeNoModel  Code = "no-model"
	// CodeHook is a hook that refused a prompt or ended the turn.
	CodeHook Code = "hook"
)

// Error is an error with a code that stays when its words change.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Is reports whether target has the code of e.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

// Errorf is an error with code.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Errors to compare with; errors.Is looks at the code alone.
var (
	ErrInvalid        = &Error{Code: CodeInvalid, Message: "invalid request"}
	ErrNotFound       = &Error{Code: CodeNotFound, Message: "not found"}
	ErrBusy           = &Error{Code: CodeBusy, Message: "a turn runs"}
	ErrAnswered       = &Error{Code: CodeAnswered, Message: "already answered"}
	ErrSnapshotNeeded = &Error{Code: CodeSnapshotNeeded, Message: "the events after this cursor are gone; take a snapshot"}
	ErrClosing        = &Error{Code: CodeClosing, Message: "the service is ending"}
	ErrVersion        = &Error{Code: CodeVersion, Message: "the client and the service speak different protocols"}
)

// AsError is err as it travels: with the code of the *Error in it, else
// CodeInternal, and all of its words. Nil stays nil.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	code := CodeInternal
	if e, ok := errors.AsType[*Error](err); ok {
		code = e.Code
	}
	return &Error{Code: code, Message: err.Error()}
}
