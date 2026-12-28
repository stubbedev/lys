package agentsapi

import "fmt"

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
	CodeVersion  Code = "version"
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
	ErrVersion        = &Error{Code: CodeVersion, Message: "the client and the service speak different protocols"}
)
