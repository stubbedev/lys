package contactstest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/clientbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Window is a Contacts window that only notes what it is asked for.
type Window struct {
	known []contactsapi.CardID
	mu    sync.Mutex
	asked []string
}

// ServeWindow serves a window that knows people on conn until the test ends.
func ServeWindow(t testing.TB, conn *dbus.Conn, people ...contactsapi.CardID) *Window {
	t.Helper()
	w := &Window{known: people}
	release, err := clientbus.Serve(conn, w)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return w
}

// Asked is what the window was asked for so far.
func (w *Window) Asked() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.asked)
}

func (w *Window) note(what string, args ...any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, fmt.Sprintf(what, args...))
}

// Person implements clientbus.Host.
func (w *Window) Person(_ context.Context, id contactsapi.CardID) (contactsapi.Person, error) {
	if !slices.Contains(w.known, id) {
		return contactsapi.Person{}, contactsapi.ErrNoSuchPerson
	}
	return contactsapi.Person{ID: id}, nil
}

// Open implements clientbus.Host.
func (w *Window) Open(id contactsapi.CardID, token string) { w.note("open %s %s", id, token) }

// Search implements clientbus.Host.
func (w *Window) Search(words, token string) { w.note("search %s %s", words, token) }

// Begin implements clientbus.Host.
func (w *Window) Begin(who contactsapi.Mailbox, token string) {
	w.note("new %s %s %s", who.Name, who.Address, token)
}
