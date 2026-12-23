package dbusx

import (
	"errors"
	"fmt"
	"slices"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Names of the standard org.freedesktop.DBus errors, which all begin with
// StandardErrors.
const (
	StandardErrors = BusName + ".Error."

	NameFailed                           = StandardErrors + "Failed"
	NameInvalidArgs                      = StandardErrors + "InvalidArgs"
	NameAccessDenied                     = StandardErrors + "AccessDenied"
	NameInteractiveAuthorizationRequired = StandardErrors + "InteractiveAuthorizationRequired"
	NameNotSupported                     = StandardErrors + "NotSupported"
	NameUnknownObject                    = StandardErrors + "UnknownObject"
	NameUnknownInterface                 = StandardErrors + "UnknownInterface"
	NameUnknownMethod                    = StandardErrors + "UnknownMethod"
	NameUnknownProperty                  = StandardErrors + "UnknownProperty"
	NamePropertyReadOnly                 = StandardErrors + "PropertyReadOnly"
	NameServiceUnknown                   = StandardErrors + "ServiceUnknown"
	NameHasNoOwner                       = StandardErrors + "NameHasNoOwner"
	NameNoReply                          = StandardErrors + "NoReply"
	NameTimeout                          = StandardErrors + "Timeout"
	NameDisconnected                     = StandardErrors + "Disconnected"
)

// Names of the errors every lys interface shares.
const (
	NameNotFound    = lysErrors + "NotFound"
	NameRefused     = lysErrors + "Refused"
	NameCancelled   = lysErrors + "Cancelled"
	NameUnavailable = lysErrors + "Unavailable"
	NameBusy        = lysErrors + "Busy"

	lysErrors = "dev.stubbe.lys.Error."
)

// NamedError is a failure the bus has a name for. A server that fails
// with an error wrapping it answers under that name (Refuse), and the
// error its client then gets satisfies errors.Is with the same value.
type NamedError struct {
	name string
	// means are the names it is received under besides its own.
	means []string
	text  string
}

// NewNamedError is a failure particular to one interface, which name
// carries on the bus. It is for what the shared errors cannot say.
func NewNamedError(name, text string) *NamedError { return &NamedError{name: name, text: text} }

func (e *NamedError) Error() string { return e.text }

// Errorf is an error that is e and reads as format says, for a service that
// can say which thing was not found or why it refused.
func (e *NamedError) Errorf(format string, args ...any) error {
	return wordedError{text: fmt.Sprintf(format, args...), is: e}
}

type wordedError struct {
	text string
	is   *NamedError
}

func (e wordedError) Error() string { return e.text }

func (e wordedError) Unwrap() error { return e.is }

func (e *NamedError) carriedBy(name string) bool {
	return name == e.name || slices.Contains(e.means, name)
}

// The failures every lys interface shares.
var (
	// ErrNotFound: the named thing does not exist.
	ErrNotFound = &NamedError{name: NameNotFound, text: "not found"}
	// ErrRefused: policy or the user said no.
	ErrRefused = &NamedError{name: NameRefused, text: "refused"}
	// ErrCancelled: the user closed the dialog.
	ErrCancelled = &NamedError{name: NameCancelled, text: "cancelled"}
	// ErrUnavailable: there is no hardware, backend or feature to do it
	// with. A client also gets it from a service that does not serve the
	// object, the interface or the property it asked for.
	ErrUnavailable = &NamedError{name: NameUnavailable, means: []string{NameUnknownObject, NameUnknownInterface, NameUnknownProperty}, text: "unavailable"}
	// ErrBusy: the same thing is already running.
	ErrBusy = &NamedError{name: NameBusy, text: "already running"}
	// ErrInvalidArgs: an argument is malformed.
	ErrInvalidArgs = &NamedError{name: NameInvalidArgs, text: "invalid argument"}
	// ErrNotRunning: nothing owns the service's bus name, or its owner
	// left without answering. It is a client's finding, which no server
	// answers with.
	ErrNotRunning = &NamedError{means: []string{NameServiceUnknown, NameHasNoOwner, NameNoReply}, text: "not running"}
)

var answered = [...]*NamedError{ErrNotFound, ErrRefused, ErrCancelled, ErrUnavailable, ErrBusy, ErrInvalidArgs}

// Refuse is the answer to a method call whose work ended in err: none
// for nil, else err's message under the name of the NamedError err is,
// or under Failed when it is none. A failure another service answered
// with is refused under the same shared name; one that is not running
// is Failed here, since this service is.
func Refuse(err error) *dbus.Error {
	if err == nil {
		return nil
	}
	return dbus.NewError(nameOf(err), []any{err.Error()})
}

func nameOf(err error) string {
	if own, ok := errors.AsType[*NamedError](err); ok && own.name != "" {
		return own.name
	}
	for _, shared := range answered {
		if errors.Is(err, shared) {
			return shared.name
		}
	}
	return NameFailed
}

// Failed is fdo::Error::Failed(msg).
func Failed(msg string) *dbus.Error { return dbus.NewError(NameFailed, []any{msg}) }

// InvalidArgs is fdo::Error::InvalidArgs(msg).
func InvalidArgs(msg string) *dbus.Error { return dbus.NewError(NameInvalidArgs, []any{msg}) }

// replyError is an error a call was answered with, which is each
// NamedError its name carries.
type replyError struct {
	error
	name string
}

func (e replyError) Unwrap() error { return e.error }

func (e replyError) Is(target error) bool {
	named, ok := target.(*NamedError)
	return ok && named.carriedBy(e.name)
}

// received is the failure of a call as its caller tells it apart with
// errors.Is.
func received(err error) error {
	if reply, ok := errors.AsType[dbus.Error](err); ok {
		return replyError{error: err, name: reply.Name}
	}
	return err
}

// Unowned reports a call that failed because nobody owns the name it
// was sent to.
func Unowned(err error) bool {
	reply, ok := errors.AsType[dbus.Error](err)
	return ok && (reply.Name == NameServiceUnknown || reply.Name == NameHasNoOwner)
}

// Gone reports a call that failed because its destination is not there:
// nobody owns the name, or its owner went away before answering. A call
// whose only effect is to take back what the destination held has
// nothing left to do then.
func Gone(err error) bool { return errors.Is(received(err), ErrNotRunning) }
