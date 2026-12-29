// Package clientbus serves dev.stubbe.lys.NotesClient1, by which others have
// the Notes window show, find or begin a note.
package clientbus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
)

const (
	lookupTimeout = 30 * time.Second
	maxWords      = 4096
)

// Host is the window.
type Host interface {
	// Entry looks up a note that is to be shown.
	Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error)
	Open(id notesapi.ID, token string)
	OpenSmall(id notesapi.ID, token string)
	Search(words, token string)
	Write(token string)
	WriteSmall(token string)
}

type methods struct{ host Host }

// Serve has host asked on conn until release.
func Serve(conn *dbus.Conn, host Host) (release func(), err error) {
	release, err = dbusx.Serve(conn, dbusx.Service{
		Name: notesapi.AppAddress.Name, Path: notesapi.AppAddress.Path, Interface: notesapi.AppInterface, Methods: methods{host: host},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", notesapi.AppAddress.Name, err)
	}
	return release, nil
}

func (m methods) there(id notesapi.ID) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	_, err := m.host.Entry(ctx, id)
	switch {
	case errors.Is(err, notesapi.ErrNoSuchNote):
		return dbusx.Refuse(fmt.Errorf("%q: %w", id, notesapi.ErrNoSuchNote))
	case err != nil:
		return dbusx.Failed(fmt.Sprintf("look up the note %q: %v", id, err))
	}
	return nil
}

// Open shows a note in the window.
func (m methods) Open(id notesapi.ID, token string) *dbus.Error {
	if err := m.there(id); err != nil {
		return err
	}
	m.host.Open(id, token)
	return nil
}

// OpenSmall shows a note in a small window of its own.
func (m methods) OpenSmall(id notesapi.ID, token string) *dbus.Error {
	if err := m.there(id); err != nil {
		return err
	}
	m.host.OpenSmall(id, token)
	return nil
}

// Search lists the notes that have words.
func (m methods) Search(words, token string) *dbus.Error {
	if len(words) > maxWords {
		return dbusx.InvalidArgs(fmt.Sprintf("%d bytes of words: want at most %d", len(words), maxWords))
	}
	m.host.Search(words, token)
	return nil
}

// Write begins a note.
func (m methods) Write(token string) *dbus.Error {
	m.host.Write(token)
	return nil
}

// WriteSmall begins a note in a small window of its own.
func (m methods) WriteSmall(token string) *dbus.Error {
	m.host.WriteSmall(token)
	return nil
}
