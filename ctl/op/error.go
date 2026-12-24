package op

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/i18n"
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
	Service   locale.Text
	Provider  string
	Err       error

	// implied says that Kind tells a person all that Err does.
	implied bool
	// unasked says that the call ended before it reached the service.
	unasked bool
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string { return e.In(locale.English()) }

// In is the error in l's language, as in "audio volume: the audio service
// is not running".
func (e *Error) In(l *i18n.Loader) string {
	if e.Operation == "" {
		return e.ReasonIn(l)
	}
	return locale.Say("ctl-error-operation", locale.Str("operation", e.Operation), locale.Str("failure", e.ReasonIn(l))).In(l)
}

// ReasonIn is the error in l's language without the operation it is about.
func (e *Error) ReasonIn(l *i18n.Loader) string {
	service := locale.Said("service", e.Service)
	switch {
	case e.Kind == Misused || e.Service == nil || e.unasked:
		return locale.ErrorIn(e.Err, l)
	case e.Kind == NotRunning:
		reason := locale.Say("ctl-error-not-running", service)
		if e.Provider != "" {
			reason = locale.Say("ctl-error-not-running-provided", service, locale.Str("provider", e.Provider))
		}
		if e.implied {
			return reason.In(l)
		}
		return locale.Because(reason, e.Err).In(l)
	case errors.Is(e.Err, context.DeadlineExceeded):
		return locale.Because(locale.Say("ctl-error-timeout", service), e.Err).In(l)
	default:
		return locale.Because(e.Service, e.Err).In(l)
	}
}

// Fail is an error of a kind, in the words of the message key. An
// operation needs it only for what its service cannot tell: any other error
// it returns keeps the kind the service gives it.
func Fail(kind Kind, key locale.Key, args ...locale.Arg) error {
	return &Error{Kind: kind, Err: locale.Fail(key, args...)}
}

// Kinded is err, of a kind its service cannot tell.
func Kinded(kind Kind, err error) error { return &Error{Kind: kind, Err: err} }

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
