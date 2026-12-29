// Package clientbus serves dev.stubbe.lys.ContactsClient1, by which others have
// the Contacts window show, find or begin a contact.
package clientbus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	lookupTimeout = 30 * time.Second
	maxWords      = 4096
)

// Host is the window.
type Host interface {
	// Person looks up somebody who is to be shown.
	Person(ctx context.Context, id contactsapi.CardID) (contactsapi.Person, error)
	Open(id contactsapi.CardID, token string)
	Search(words, token string)
	Begin(who contactsapi.Mailbox, token string)
}

type methods struct{ host Host }

// Serve has host asked on conn until release.
func Serve(conn *dbus.Conn, host Host) (release func(), err error) {
	release, err = dbusx.Serve(conn, dbusx.Service{
		Name: contactsapi.AppAddress.Name, Path: contactsapi.AppAddress.Path, Interface: contactsapi.AppInterface, Methods: methods{host: host},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", contactsapi.AppAddress.Name, err)
	}
	return release, nil
}

func tooLong(text string) *dbus.Error {
	if len(text) > maxWords {
		return dbusx.InvalidArgs(fmt.Sprintf("%d bytes of words: want at most %d", len(text), maxWords))
	}
	return nil
}

// Open shows a person.
func (m methods) Open(id contactsapi.CardID, token string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	_, err := m.host.Person(ctx, id)
	switch {
	case errors.Is(err, contactsapi.ErrNoSuchPerson):
		return dbusx.Refuse(fmt.Errorf("%q: %w", id, contactsapi.ErrNoSuchPerson))
	case err != nil:
		return dbusx.Failed(fmt.Sprintf("look up the person %q: %v", id, err))
	}
	m.host.Open(id, token)
	return nil
}

// Search lists the people whom words fit.
func (m methods) Search(words, token string) *dbus.Error {
	if err := tooLong(words); err != nil {
		return err
	}
	m.host.Search(words, token)
	return nil
}

// New begins the contact of somebody.
func (m methods) New(who contactsapi.Mailbox, token string) *dbus.Error {
	if err := tooLong(who.Name + who.Address); err != nil {
		return err
	}
	m.host.Begin(who, token)
	return nil
}
