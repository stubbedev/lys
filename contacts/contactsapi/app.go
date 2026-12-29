package contactsapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ClientProgram = "lys-contacts-client"
	// AppID is the Contacts window's, as its desktop file is named.
	AppID        = "dev.stubbe.lys.contacts"
	AppInterface = "dev.stubbe.lys.ContactsClient1"
)

var AppAddress = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/ContactsClient", Interface: AppInterface, Activatable: true}

// App asks the Contacts window, which the first call starts. A token is an
// activation token, "" for none, which has the window come to the front. A
// person that is gone is refused with ErrNoSuchPerson.
type App struct{ remote dbusx.Remote }

func NewApp(conn *dbus.Conn) App { return App{remote: dbusx.NewRemote(conn, AppAddress)} }

func (a App) tell(ctx context.Context, what, method string, args ...any) error {
	if err := a.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Open shows a person.
func (a App) Open(ctx context.Context, id CardID, token string) error {
	return a.tell(ctx, "show a person", "Open", id, token)
}

// Search lists the people whom words fit.
func (a App) Search(ctx context.Context, words, token string) error {
	return a.tell(ctx, "search the people in their window", "Search", words, token)
}

// New begins the contact of somebody, whom the zero Mailbox tells nothing of.
func (a App) New(ctx context.Context, who Mailbox, token string) error {
	return a.tell(ctx, "begin a contact", "New", who, token)
}
