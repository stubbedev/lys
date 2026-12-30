package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
)

// kindName is what a kind of error looks like, and a sentence does not.
var kindName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)

// loggable is an error that says why in place of what the error says.
type loggable struct {
	why string
	err error
}

func (l loggable) Error() string { return l.why }

func (l loggable) Unwrap() error { return l.err }

// Label names e by its provider, status and kind, with nothing of what the
// provider wrote.
func (e *Error) Label() string {
	label := e.Provider + ": an error in the stream"
	if e.Status > 0 {
		label = fmt.Sprintf("%s: %d %s", e.Provider, e.Status, http.StatusText(e.Status))
	}
	if kindName.MatchString(e.Kind) {
		label += " (" + e.Kind + ")"
	}
	return label
}

// Loggable is err as a log may hold it. A provider's error can quote the
// request it answers, and with it the conversation, so of an Error it says
// only the provider, the status and the kind.
func Loggable(err error) error {
	if e, ok := errors.AsType[*Error](err); ok {
		return loggable{e.Label(), err}
	}
	if e, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		return loggable{fmt.Sprintf("the provider's answer cannot be read: %q is not a %s", e.Field, e.Type), err}
	}
	return err
}
