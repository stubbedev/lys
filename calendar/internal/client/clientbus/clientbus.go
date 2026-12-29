// Package clientbus serves dev.stubbe.lys.CalendarClient1, by which others
// have the Calendar window show a day, an event or a todo, or begin an
// event or a todo.
package clientbus

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/link"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	lookupTimeout = 30 * time.Second
	maxWords      = 4096
	maxPeople     = 500
)

// Host is the window.
type Host interface {
	// Event and Todo look up what is to be shown.
	Event(ctx context.Context, k calendarapi.Key) (calendarapi.Details, error)
	Todo(ctx context.Context, k calendarapi.Key) (calendarapi.Task, error)
	ShowDay(day calendarapi.Moment, token string)
	ShowEvent(d calendarapi.Details, token string)
	ShowTodo(t calendarapi.Task, token string)
	Begin(d calendarapi.Draft, token string)
	BeginTodo(d calendarapi.TodoDraft, token string)
}

type methods struct{ host Host }

// Serve has host asked on conn until release.
func Serve(conn *dbus.Conn, host Host) (release func(), err error) {
	release, err = dbusx.Serve(conn, dbusx.Service{
		Name: calendarapi.AppAddress.Name, Path: calendarapi.AppAddress.Path, Interface: calendarapi.AppInterface, Methods: methods{host: host},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", calendarapi.AppAddress.Name, err)
	}
	return release, nil
}

func checkMoments(of ...calendarapi.Moment) *dbus.Error {
	for _, m := range of {
		if _, err := m.Parse(time.UTC); err != nil {
			return dbusx.InvalidArgs(err.Error())
		}
	}
	return nil
}

func checkWords(of ...string) *dbus.Error {
	for _, s := range of {
		if len(s) > maxWords {
			return dbusx.InvalidArgs(fmt.Sprintf("%d bytes of words: want at most %d", len(s), maxWords))
		}
	}
	return nil
}

func checkLink(address string) *dbus.Error {
	if address != "" && !link.Safe(address) {
		return dbusx.InvalidArgs(fmt.Sprintf("the link %q: want one to the web, to mail or to something in an app of lys", address))
	}
	return nil
}

// OpenDay shows a day.
func (m methods) OpenDay(day calendarapi.Moment, token string) *dbus.Error {
	if err := checkMoments(day); err != nil {
		return err
	}
	m.host.ShowDay(day, token)
	return nil
}

// find looks up what k is of; what there is none of is refused by name.
func find[T any](what string, k calendarapi.Key, look func(context.Context, calendarapi.Key) (T, error)) (T, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	found, err := look(ctx, k)
	switch {
	case errors.Is(err, calendarapi.ErrNoSuchEntry):
		return found, dbusx.Refuse(fmt.Errorf("%s %d: %w", what, k.Entry, calendarapi.ErrNoSuchEntry))
	case err != nil:
		return found, dbusx.Failed(fmt.Sprintf("look up %s %d: %v", what, k.Entry, err))
	}
	return found, nil
}

// OpenEvent shows an event.
func (m methods) OpenEvent(k calendarapi.Key, token string) *dbus.Error {
	d, err := find("event", k, m.host.Event)
	if err != nil {
		return err
	}
	m.host.ShowEvent(d, token)
	return nil
}

// OpenTodo shows a todo.
func (m methods) OpenTodo(k calendarapi.Key, token string) *dbus.Error {
	t, err := find("todo", k, m.host.Todo)
	if err != nil {
		return err
	}
	m.host.ShowTodo(t, token)
	return nil
}

// NewEvent begins an event.
func (m methods) NewEvent(d calendarapi.Draft, token string) *dbus.Error {
	if len(d.People) > maxPeople {
		return dbusx.InvalidArgs(fmt.Sprintf("%d people: want at most %d", len(d.People), maxPeople))
	}
	if err := cmp.Or(checkWords(d.Words, d.Title, d.Link), checkLink(d.Link), checkMoments(d.Start, d.End)); err != nil {
		return err
	}
	m.host.Begin(d, token)
	return nil
}

// NewTodo begins a todo.
func (m methods) NewTodo(d calendarapi.TodoDraft, token string) *dbus.Error {
	if err := cmp.Or(checkWords(d.Title, d.Link), checkLink(d.Link)); err != nil {
		return err
	}
	m.host.BeginTodo(d, token)
	return nil
}
