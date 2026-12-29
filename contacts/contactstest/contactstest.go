// Package contactstest is a contacts service for the tests of what asks one: a
// real one over a store of the test's own, that syncs with nothing and whose
// clock stands still.
package contactstest

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactsbus"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Name is what the address book that is there from the start is called.
const Name = "Home"

// Silent is a service.Signals that tells nobody.
type Silent struct{}

func (Silent) People([]contactsapi.BookID) {}
func (Silent) Books([]contactsapi.Book)    {}

// Decode reads the pictures that the standard library does.
func Decode(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// New is a service at the time of now that tells signals. It is closed when the
// test ends.
func New(t testing.TB, now time.Time, signals service.Signals) *service.Service {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "contacts.db"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := service.New(t.Context(), service.Config{
		Store: db, Signals: signals, Now: func() time.Time { return now }, After: func(time.Duration) <-chan time.Time { return nil },
		NewID: itemsynctest.Counter("id"), NeedsSignIn: func(error) bool { return false }, Decode: Decode, LocalName: Name,
		Fetch: func(context.Context, string) ([]byte, error) { return nil, errors.New("a test has no network") },
		Log:   func(err error) { t.Log(err) },
	})
	if err != nil {
		t.Fatal(errors.Join(err, db.Close()))
	}
	t.Cleanup(func() {
		if err := errors.Join(s.Close(), db.Close()); err != nil {
			t.Error(err)
		}
	})
	return s
}

// Serve serves a New service on conn until the test ends.
func Serve(t testing.TB, conn *dbus.Conn, now time.Time) *service.Service {
	t.Helper()
	s := New(t, now, contactsbus.Signals{Conn: conn, Failed: func(err error) { t.Log(err) }})
	release, err := contactsbus.Serve(conn, s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return s
}
