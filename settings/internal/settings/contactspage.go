package settings

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const contactsPageID = "contacts"

// contactsControl is what the page asks of lys-contacts, and of lys-accounts
// whose the address books are.
type contactsControl interface {
	Books(ctx context.Context) ([]contactsapi.Book, error)
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	SetUsual(ctx context.Context, id contactsapi.BookID) (contactsapi.Token, error)
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Close() error
}

type contactsConnection struct {
	contactsapi.Client
	accountsLink
}

func openContacts() (contactsControl, error) {
	link, err := linkAccounts()
	if err != nil {
		return nil, err
	}
	return contactsConnection{contactsapi.NewClient(link.conn), link}, nil
}

func contactsPage(*config.Config) pageSpec {
	const usual = "settings-section-contacts-new"
	return pageSpec{
		id: contactsPageID, navKey: "settings-nav-contacts", icon: symbolic.BookUser,
		header:  "settings-page-contacts",
		lead:    func(k *kit) widget.Widget { return newContactsPanel(k).widget() },
		panel:   []panelSetting{{settingspage.ContactsPath, usual, usual}},
		related: linksTo(pageLink{onlineAccountsID, "settings-mail-link-accounts"}),
	}
}

// contactsPanel chooses the address book that new contacts go to.
type contactsPanel struct {
	onBox
	k       *kit
	live    followed[contactsControl]
	rows    *widget.ItemGroup
	state   *cardState
	outcome *inlineState
	listed  []bookRow
	// syncing is while the radios are set to what is so.
	syncing bool
}

// bookRow is an address book to choose.
type bookRow struct {
	id    contactsapi.BookID
	row   *settingRow
	radio *widget.CheckButton
}

func newContactsPanel(k *kit) *contactsPanel {
	p := &contactsPanel{k: k, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState()}
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("contacts-settings")
	p.root.Append(p.outcome.widget(), false)
	p.root.Append(newSection(k, "settings-section-contacts-new", p.rows), false)
	p.state.Loading(locale.T().Get("settings-contacts-reading"))
	p.show(nil, nil)
	p.open()
	return p
}

func (p *contactsPanel) open() { p.live.open(p.k, p.k.contacts, p.load, p.unread) }

func (p *contactsPanel) close() { p.live.close() }

type booksRead struct {
	books    []contactsapi.Book
	accounts []accountsapi.Account
}

func (p *contactsPanel) load() {
	ask(p.k, &p.live, func(ctx context.Context, ctl contactsControl) (booksRead, error) {
		books, err := ctl.Books(ctx)
		if err != nil {
			return booksRead{}, err
		}
		accounts, err := ctl.Accounts(ctx)
		return booksRead{books, accounts}, err
	}, func(r booksRead, err error) {
		if err != nil {
			p.unread(err)
			return
		}
		writable := slices.DeleteFunc(r.books, func(b contactsapi.Book) bool { return b.ReadOnly })
		if len(writable) == 0 {
			p.state.Empty(symbolic.BookUser, locale.T().Get("settings-contacts-none"))
		} else {
			p.state.Clear()
		}
		p.show(writable, r.accounts)
	})
}

func (p *contactsPanel) unread(err error) {
	retry := p.load
	if p.live.at == nil {
		retry = p.open
	}
	p.state.Error(locale.T().Get("settings-contacts-unread"), err, retry)
	p.show(nil, nil)
}

func (p *contactsPanel) show(books []contactsapi.Book, accounts []accountsapi.Account) {
	if len(p.listed) == 0 || !slices.EqualFunc(books, p.listed, func(b contactsapi.Book, r bookRow) bool { return b.ID == r.id }) {
		p.build(books)
	}
	p.syncing = true
	defer func() { p.syncing = false }()
	for i, b := range books {
		r := p.listed[i]
		r.row.SetTitle(b.Name)
		r.row.SetDescription(p.k.bookPlace(b, accounts))
		r.radio.SetAccessibleName(b.Name)
		r.radio.SetChecked(b.Usual)
	}
}

func (p *contactsPanel) build(books []contactsapi.Book) {
	p.rows.Clear()
	p.rows.Append(p.state.widget())
	p.listed = make([]bookRow, len(books))
	for i, b := range books {
		radio := widget.NewCheckButton(false)
		if i > 0 {
			radio.SetGroup(p.listed[0].radio)
		}
		radio.OnChanged = func(on bool) {
			if on && !p.syncing {
				p.choose(b.ID)
			}
		}
		p.listed[i] = bookRow{b.ID, p.k.row("", "").chosenBy(radio), radio}
		p.rows.Append(p.listed[i].row)
	}
}

// bookPlace is where an address book is kept.
func (k *kit) bookPlace(b contactsapi.Book, accounts []accountsapi.Account) string {
	switch b.Kind {
	case contactsapi.Local:
		return locale.T().Get("settings-kept-here")
	case contactsapi.Online:
		return accountCalled(accounts, b.Account)
	default:
		return k.homePath(b.Place)
	}
}

// choose has new contacts go to the address book, and shows what came of it.
func (p *contactsPanel) choose(id contactsapi.BookID) {
	ask(p.k, &p.live, func(ctx context.Context, ctl contactsControl) (contactsapi.Token, error) {
		return ctl.SetUsual(ctx, id)
	}, func(_ contactsapi.Token, err error) {
		p.outcome.Result(locale.T().Get("settings-contacts-not-changed"), err)
		p.load()
	})
}
