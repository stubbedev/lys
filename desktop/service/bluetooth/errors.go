package bluetooth

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/service/bluetooth/internal/bluez"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// NoPrimaryAdapterError is a service-level operation with no adapter to
// run on.
type NoPrimaryAdapterError struct{ Operation string }

func (e *NoPrimaryAdapterError) Error() string {
	return "bluetooth: cannot " + e.Operation + ": no primary adapter available"
}

// OperationError is a failed BlueZ call: an adapter operation or a
// device control's D-Bus error.
type OperationError struct {
	// Operation names the call, e.g. "start discovery".
	Operation string
	Err       error
}

func (e *OperationError) Error() string {
	return fmt.Sprintf("bluetooth: cannot %s: %v", e.Operation, e.Err)
}

func (e *OperationError) Unwrap() error { return e.Err }

// Failure is why BlueZ failed a call.
type Failure uint8

// The failures BlueZ tells apart. FailureOther is any other one, and an
// error that BlueZ did not answer with.
const (
	FailureOther Failure = iota
	FailureAuthenticationRejected
	FailureAuthenticationCanceled
	FailureAuthentication
	FailureAuthenticationTimeout
	FailureUnreachable
	FailureBusy
	FailureNotReady
	FailureExists
	FailureGone
)

// FailureOf is why the call that ended in err failed.
func FailureOf(err error) Failure {
	reply, ok := errors.AsType[dbus.Error](err)
	if !ok {
		return FailureOther
	}
	switch reply.Name {
	case bluez.ErrAuthenticationRejected:
		return FailureAuthenticationRejected
	case bluez.ErrAuthenticationCanceled:
		return FailureAuthenticationCanceled
	case bluez.ErrAuthenticationFailed:
		return FailureAuthentication
	case bluez.ErrAuthenticationTimeout:
		return FailureAuthenticationTimeout
	case bluez.ErrConnectionAttemptFailed:
		return FailureUnreachable
	case bluez.ErrInProgress:
		return FailureBusy
	case bluez.ErrNotReady:
		return FailureNotReady
	case bluez.ErrAlreadyExists:
		return FailureExists
	case bluez.ErrDoesNotExist:
		return FailureGone
	default:
		return FailureOther
	}
}

// NoPendingRequestError is an answer to a pairing request that is not
// the pending one: a PIN while BlueZ asks for
// a confirmation, or any answer with nothing pending.
type NoPendingRequestError struct{ RequestType string }

func (e *NoPendingRequestError) Error() string {
	return fmt.Sprintf("bluetooth: cannot provide %s: no %s request is pending", e.RequestType, e.RequestType)
}
