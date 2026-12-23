package wmipc

import (
	"errors"
	"fmt"
)

// ErrorCode is the kind of refusal an Error is.
type ErrorCode string

// The error codes.
const (
	// CodeInvalid is a request lys-wm cannot read: not JSON, too long, an
	// unknown field, params its kind does not take or an unknown action.
	CodeInvalid ErrorCode = "invalid"
	// CodeUnknownRequest is a request kind this lys-wm does not have.
	CodeUnknownRequest ErrorCode = "unknown_request"
	// CodeNotFound is a window, an output or an icon that is not there.
	CodeNotFound ErrorCode = "not_found"
	// CodeRefused is a request that failed for a reason only its message
	// says.
	CodeRefused ErrorCode = "refused"
	// CodeNoOutputLit is a change of the outputs that would leave none
	// showing the desktop: every output off, or every one left mirroring
	// another.
	CodeNoOutputLit ErrorCode = "no_output_lit"
	// CodeLayoutStale is a WorkspaceLayout that names a window or an
	// output that is gone.
	CodeLayoutStale ErrorCode = "layout_stale"
	// CodeLayoutImpossible is a WorkspaceLayout that cannot be built: a
	// workspace below 1, an empty group, a ratio not above 0, a window
	// named twice, a tree that does not match the workspace's kind of
	// layout, a floating rect off its output.
	CodeLayoutImpossible ErrorCode = "layout_impossible"
)

// Error is a request lys-wm refused. It matches the errors below by its
// code alone, whatever its message.
type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Is reports whether target is an Error of the same code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// One error per code, for errors.Is and for lys-wm to wrap: an error that
// wraps one is answered with its code.
var (
	ErrInvalid          = &Error{CodeInvalid, "bad request"}
	ErrUnknownRequest   = &Error{CodeUnknownRequest, "unknown request"}
	ErrNotFound         = &Error{CodeNotFound, "not found"}
	ErrRefused          = &Error{CodeRefused, "refused"}
	ErrNoOutputLit      = &Error{CodeNoOutputLit, "the change would leave no output showing the desktop"}
	ErrLayoutStale      = &Error{CodeLayoutStale, "the layout names a window or an output that is gone"}
	ErrLayoutImpossible = &Error{CodeLayoutImpossible, "the layout cannot be built"}
)

// NotFound is a CodeNotFound Error that says what is not there.
func NotFound(format string, args ...any) error {
	return &Error{CodeNotFound, fmt.Sprintf(format, args...)}
}

// Refusal is the error lys-wm answers a request that failed with err: of
// the code err carries, or CodeRefused.
func Refusal(err error) *Error {
	code := CodeRefused
	if coded, ok := errors.AsType[*Error](err); ok {
		code = coded.Code
	}
	return &Error{Code: code, Message: err.Error()}
}
