package settings

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeContacts struct {
	all       []contactsapi.Book
	readErr   error
	changeErr error
	closed    int
}

func (c *fakeContacts) Books(context.Context) ([]contactsapi.Book, error) {
	return slices.Clone(c.all), c.readErr
}

func (c *fakeContacts) Accounts(context.Context) ([]accountsapi.Account, error) {
	return []accountsapi.Account{googleAccount(), workAccount()}, nil
}

func (c *fakeContacts) SetUsual(_ context.Context, id contactsapi.BookID) (contactsapi.Token, error) {
	if c.changeErr != nil {
		return "", c.changeErr
	}
	for i := range c.all {
		c.all[i].Usual = c.all[i].ID == id
	}
	return "", nil
}

func (c *fakeContacts) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return make(chan struct{}), func() error { return nil }, nil
}

func (c *fakeContacts) Close() error {
	c.closed++
	return nil
}

func someBooks() *fakeContacts {
	return &fakeContacts{all: []contactsapi.Book{
		{ID: "mine", Kind: contactsapi.Local, Name: "Personal", Usual: true},
		{ID: "colleagues", Kind: contactsapi.Online, Account: "work", Name: "Colleagues"},
		{ID: "directory", Kind: contactsapi.Online, Account: "work", Name: "Directory", ReadOnly: true},
		{ID: "club", Kind: contactsapi.Folder, Place: "/home/ada/Club", Name: "Club"},
	}}
}

func contactsPanelOf(t *testing.T, ctl *fakeContacts) *contactsPanel {
	t.Helper()
	k := testKit(t, "")
	k.contacts = func() (contactsControl, error) { return ctl, nil }
	k.host.env = atHome
	return newContactsPanel(k)
}

// usual is the name of the address book that is chosen.
func (p *contactsPanel) usual() string {
	for _, r := range p.listed {
		if r.radio.Checked() {
			return r.row.Title()
		}
	}
	return ""
}

func TestOnlyAddressBooksThatTakeNewContactsAreOffered(t *testing.T) {
	p := contactsPanelOf(t, someBooks())
	want := []string{"Personal: " + worded("settings-kept-here"), "Colleagues: Work", "Club: ~/Club"}
	got := make([]string, len(p.listed))
	for i, r := range p.listed {
		got[i] = r.row.Title() + ": " + i18n.Unisolated(r.row.Description())
	}
	if !slices.Equal(got, want) || p.usual() != "Personal" {
		t.Errorf("offers %q with %q chosen, want %q", got, p.usual(), want)
	}
}

func TestNewContactsGoWhereChosen(t *testing.T) {
	ctl := someBooks()
	p := contactsPanelOf(t, ctl)
	club := p.listed[2]
	club.row.ClickAt(widget.Point{})
	if !ctl.all[3].Usual || ctl.all[0].Usual || p.usual() != "Club" {
		t.Errorf("%q is chosen of %+v", p.usual(), ctl.all)
	}
	if p.listed[2].row != club.row {
		t.Error("a choice built the rows anew, under the pointer")
	}
	ctl.changeErr = errors.New("database is locked")
	p.listed[1].radio.SetChecked(true)
	if p.usual() != "Club" || p.outcome.Text() != worded("settings-contacts-not-changed") {
		t.Errorf("a refused choice leaves %q chosen and says %q", p.usual(), p.outcome.Text())
	}
}

func TestWithoutAnAddressBookToWriteToThePageSaysSo(t *testing.T) {
	ctl := someBooks()
	ctl.all = ctl.all[2:3]
	p := contactsPanelOf(t, ctl)
	if len(p.listed) != 0 || p.state.root.Title() != worded("settings-contacts-none") {
		t.Errorf("offers %d address books and says %q", len(p.listed), p.state.root.Title())
	}
}

func TestAddressBooksThatCannotBeReadAreTriedAgain(t *testing.T) {
	ctl := someBooks()
	ctl.readErr = errors.New("no such table")
	p := contactsPanelOf(t, ctl)
	if !p.state.kind.failed() || len(p.listed) != 0 {
		t.Error("address books that were not read are offered")
	}
	ctl.readErr = nil
	p.state.runAction()
	if p.state.kind.shown() || len(p.listed) != 3 {
		t.Errorf("tried again, %d address books are offered", len(p.listed))
	}
	p.close()
	if ctl.closed != 1 {
		t.Errorf("closed the connection %d times", ctl.closed)
	}
}

func TestTheAddressBookOfNewContactsIsFoundOnItsPage(t *testing.T) {
	k := testKit(t, "")
	k.contacts = func() (contactsControl, error) { return someBooks(), nil }
	win := laidOutPageOf(k, "overview", windowWidth)
	win.request(launch{setting: settingspage.ContactsPath})
	if win.pageID != contactsPageID {
		t.Errorf("it opens on %q", win.pageID)
	}
}

func TestTheContactsPageMatchesItsGolden(t *testing.T) {
	checkPageGolden(t, contactsPageID, func(k *kit) {
		k.contacts = func() (contactsControl, error) { return someBooks(), nil }
		k.host.env = atHome
	})
}
