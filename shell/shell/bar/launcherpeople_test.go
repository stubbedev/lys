package bar

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/mail"
)

// writer is lys-mail-client, which notes to whom messages are begun.
type writer struct {
	mu  sync.Mutex
	to  [][]string
	err error
}

func (w *writer) Compose(to []string, _ string, _ []mailapi.File, _ string) *dbus.Error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.to = append(w.to, to)
	if w.err != nil {
		return dbusx.Refuse(w.err)
	}
	return nil
}

func (w *writer) begun() [][]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.to)
}

func TestTheLauncherHasNoCardsOfPeopleWithoutContacts(t *testing.T) {
	if p := launcherPeople(headless(t, ModuleContext{}), &contactstest.Desk{}); p != nil {
		t.Errorf("it has %+v", p)
	}
	if p := launcherPeople(headless(t, ModuleContext{Contacts: &contactsapi.Client{}}), &contactstest.Desk{}); p == nil || p.Write != nil {
		t.Errorf("without lys-mail it has %+v, want cards that write to nobody", p)
	}
}

func TestTheCardsOfTheLauncherOpenContactsAndBeginMails(t *testing.T) {
	ada := contactsapi.Mailbox{Name: "Lovelace, Ada", Address: "ada@example.org"}
	for _, tc := range []struct {
		name  string
		fails error
	}{
		{"answered", nil},
		{"refused", errors.New("not now")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			served := bus.Conn(t)
			client := &writer{err: tc.fails}
			if err := served.Export(client, mailapi.AppAddress.Path, mailapi.AppInterface); err != nil {
				t.Fatal(err)
			}
			if _, err := served.RequestName(mailapi.AppAddress.Name, dbus.NameFlagDoNotQueue); err != nil {
				t.Fatal(err)
			}
			var desk contactstest.Desk
			desk.Fail(tc.fails)
			said := make(chan string, 3)
			ctx := headless(t, ModuleContext{
				Contacts: &contactsapi.Client{}, Mailbox: &mailbox{bus: mail.NewBus(bus.Conn(t))},
				Toast: func(label, _ string) { said <- label },
			})
			p := launcherPeople(ctx, &desk)
			for _, step := range []struct {
				do   func()
				says string
			}{
				{func() { p.Open("b7/ada") }, personcard.Unanswered()},
				{func() { p.New(ada) }, personcard.Unanswered()},
				{func() { p.Write(ada) }, search.MailFailure(tc.fails)},
			} {
				step.do()
				awaitWork(t, "the other app to be asked", ctx.gen.waitWork)
				var got, want []string
				for len(said) > 0 {
					got = append(got, <-said)
				}
				if tc.fails != nil {
					want = []string{step.says}
				}
				if !slices.Equal(got, want) {
					t.Errorf("it says %q, want %q", got, want)
				}
			}
			if got, want := desk.Asked(), []string{"open b7/ada", "new Lovelace, Ada ada@example.org"}; !slices.Equal(got, want) {
				t.Errorf("Contacts was asked %q, want %q", got, want)
			}
			if got := client.begun(); len(got) != 1 || !slices.Equal(got[0], []string{`"Lovelace, Ada" <ada@example.org>`}) {
				t.Errorf("mails are begun to %q", got)
			}
		})
	}
}
