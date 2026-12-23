package op

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Kind is why an operation did not do what was asked. Its value is the
// exit status of the command.
type Kind int

const (
	// Failed is an operation the service took on and did not manage.
	Failed Kind = iota + 1
	// Misused is a command line, or a set of arguments, that is not one.
	Misused
	// NotRunning is a service that is not there to ask.
	NotRunning
	// Refused is an operation somebody said no to: the person, or the
	// policy that guards it.
	Refused
	// OtherVersion is a service that speaks another version of its protocol
	// than this program does, as one that has not been restarted since an
	// update.
	OtherVersion
)

func (k Kind) String() string {
	return [...]string{Failed: "failed", Misused: "misused", NotRunning: "not running", Refused: "refused", OtherVersion: "other version"}[k]
}

// Error is a failed operation: which one, on which service, and why.
type Error struct {
	Kind Kind
	// Operation is the path of the operation, as in "audio volume".
	Operation string
	Service   string
	Provider  string
	Err       error

	// implied says that Kind tells a person all that Err does.
	implied bool
	// unasked says that the call ended before it reached the service.
	unasked bool
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string {
	if e.Operation == "" {
		return e.Reason()
	}
	return e.Operation + ": " + e.Reason()
}

// Reason is the error without the operation it is about.
func (e *Error) Reason() string {
	switch {
	case e.Kind == Misused || e.Service == "" || e.unasked:
		return e.Err.Error()
	case e.Kind == NotRunning:
		reason := e.Service + " is not running"
		if e.Provider != "" {
			reason += " (" + e.Provider + " provides it)"
		}
		if e.implied {
			return reason
		}
		return reason + ": " + e.Err.Error()
	case errors.Is(e.Err, context.DeadlineExceeded):
		return e.Service + " did not answer in time: " + e.Err.Error()
	default:
		return e.Service + ": " + e.Err.Error()
	}
}

// Errorf is an error of a kind. An operation needs it only for what its
// service cannot tell: any other error it returns keeps the kind the
// service gives it.
func Errorf(kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Err: fmt.Errorf(format, args...)}
}

// KindOf is the kind of err: Failed for one that names none.
func KindOf(err error) Kind {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Kind
	}
	return Failed
}

func (c *Call) explain(err error) error {
	if err == nil {
		return nil
	}
	explained := Error{Kind: KindOf(err), Err: err}
	if e, ok := err.(*Error); ok { //nolint:errorlint // an error wrapped around a kind keeps its own text
		explained = *e
	}
	explained.Operation = strings.Join(c.path, " ")
	explained.Service, explained.Provider = c.service, c.provider
	return &explained
}
