// Package dbuscli turns D-Bus call failures into the CLI's
// user-facing messages.
//
// ServiceUnknown and NameHasNoOwner mean the shell is down, UnknownObject
// and UnknownInterface that it runs without the service, anything else
// reads "Failed to <op>: <message>". A property read's NoReply and Timeout
// are a timeout, and its other org.freedesktop.DBus errors print their
// name before the message.
package dbuscli

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Message is a user-facing CLI error, printed as "Error: <text>".
type Message string

func (m Message) Error() string { return string(m) }

// FormatError describes err from calling service's method for op.
func FormatError(service, op string, err error) error {
	de, ok := replyError(err)
	if !ok {
		return unreplied(op, err)
	}
	if why, ok := absent(service, de); ok {
		return why
	}
	return failed(op, replyText(de))
}

// FormatPropertyError describes err from reading service's property
// for op.
func FormatPropertyError(service, op string, err error) error {
	de, ok := replyError(err)
	if !ok {
		return unreplied(op, err)
	}
	if why, ok := absent(service, de); ok {
		return why
	}
	switch de.Name {
	case dbusx.NameNoReply, "org.freedesktop.DBus.Error.Timeout":
		return timedOut(op)
	}
	if strings.HasPrefix(de.Name, "org.freedesktop.DBus.Error.") {
		return failed(op, de.Name+": "+replyText(de))
	}
	return failed(op, replyText(de))
}

// absent describes a reply saying that nothing serves service.
func absent(service string, de dbus.Error) (Message, bool) {
	switch de.Name {
	case dbusx.NameServiceUnknown, dbusx.NameHasNoOwner:
		return Message(service + " service not running. Start lys-shell shell first."), true
	case dbusx.NameUnknownObject, dbusx.NameUnknownInterface:
		return Message(service + " service not available: the running lys-shell does not serve it."), true
	}
	return "", false
}

func timedOut(op string) Message { return Message(op + " timed out - service not responding") }

func failed(op, why string) Message { return Message("Failed to " + op + ": " + why) }

// unreplied describes a failure that brought no error reply.
func unreplied(op string, err error) Message {
	if errors.Is(err, context.DeadlineExceeded) {
		return timedOut(op)
	}
	return failed(op, err.Error())
}

// replyText is the reply's message, its name when it carries none.
func replyText(de dbus.Error) string {
	if len(de.Body) > 0 {
		if s, ok := de.Body[0].(string); ok {
			return s
		}
	}
	return de.Name
}

// replyError unpacks a D-Bus error reply, by value or by pointer.
func replyError(err error) (dbus.Error, bool) {
	if pe, ok := errors.AsType[*dbus.Error](err); ok && pe != nil {
		return *pe, true
	}
	return errors.AsType[dbus.Error](err)
}
