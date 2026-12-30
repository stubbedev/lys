package client

import (
	"cmp"
	"context"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/places"
	"github.com/stubbedev/lys/lib/itemsync/standing"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// pairsLimit is how many people who may be the same are offered at a time.
const pairsLimit = 50

// shelves are where people are, and what is to be settled about them.
type shelves struct {
	books    []contactsapi.Book
	groups   []contactsapi.Group
	pairs    []contactsapi.Pair
	problems []contactsapi.Problem
}

func (s shelves) book(id contactsapi.BookID) (contactsapi.Book, bool) {
	at := slices.IndexFunc(s.books, func(b contactsapi.Book) bool { return b.ID == id })
	if at < 0 {
		return contactsapi.Book{}, false
	}
	return s.books[at], true
}

func (s shelves) group(id contactsapi.GroupID) (contactsapi.Group, bool) {
	at := slices.IndexFunc(s.groups, func(g contactsapi.Group) bool { return g.ID == id })
	if at < 0 {
		return contactsapi.Group{}, false
	}
	return s.groups[at], true
}

// writable are the address books that take contacts, the usual one first.
func (s shelves) writable() []contactsapi.Book {
	out := slices.DeleteFunc(slices.Clone(s.books), func(b contactsapi.Book) bool { return b.ReadOnly })
	slices.SortStableFunc(out, func(a, b contactsapi.Book) int {
		if a.Usual == b.Usual {
			return 0
		}
		if a.Usual {
			return -1
		}
		return 1
	})
	return out
}

// removable reports an address book that can be taken away: those of an account
// stay with it, and one is always kept on this computer alone.
func (s shelves) removable(b contactsapi.Book) bool {
	switch b.Kind {
	case contactsapi.Online:
		return false
	case contactsapi.Local:
		return slices.ContainsFunc(s.books, func(o contactsapi.Book) bool { return o.Kind == contactsapi.Local && o.ID != b.ID })
	default:
		return true
	}
}

// readShelves reads what the sidebar lists. Of several reads on their way the
// last begun counts: one before it does not know the latest change.
func (c *Client) readShelves() {
	service := c.cfg.Service
	c.shelvesRead++
	read := c.shelvesRead
	ask(c, func(ctx context.Context) (s shelves, err error) {
		if s.books, err = service.Books(ctx); err != nil {
			return s, err
		}
		if s.groups, err = service.Groups(ctx); err != nil {
			return s, err
		}
		if s.pairs, err = service.Duplicates(ctx, pairsLimit); err != nil {
			return s, err
		}
		s.problems, err = service.Problems(ctx)
		return s, err
	}, func(s shelves, err error) {
		if read != c.shelvesRead {
			return
		}
		if err != nil {
			c.cfg.Log.Printf("contacts: %v", err)
			return
		}
		c.shelves = s
		c.side.refresh()
		c.page.shelved()
	})
}

// placeLooks are the message and the icon of the places by their kinds; those
// with an ID go by what that is called.
var placeLooks = [...]struct{ message, icon string }{
	PlaceAll:        {"contacts-all", symbolic.Users},
	PlaceDays:       {"contacts-days", symbolic.Cake},
	PlaceDuplicates: {"contacts-duplicates", symbolic.Merge},
	PlaceGroup:      {"contacts-groups", symbolic.Tag},
	PlaceBook:       {"contacts-books", symbolic.BookUser},
}

// title is what p is called.
func (c *Client) title(p Place) string {
	switch p.Kind {
	case PlaceGroup:
		g, _ := c.shelves.group(contactsapi.GroupID(p.ID))
		return g.Name
	case PlaceBook:
		b, _ := c.shelves.book(contactsapi.BookID(p.ID))
		return b.Name
	default:
		return locale.T().Get(placeLooks[p.Kind].message)
	}
}

// standings are the marks of the address books that are not as the server has
// them.
var standings = map[standing.State]struct{ message, icon string }{
	standing.Offline: {"contacts-state-offline", symbolic.CloudOff},
	standing.Syncing: {"contacts-state-syncing", symbolic.LoaderCircle},
	standing.SignIn:  {"contacts-state-sign-in", symbolic.KeyRound},
}

// sidebar has the groups and the address books.
type sidebar struct {
	*places.Places[Place]
	c *Client
}

func newSidebar(c *Client) *sidebar {
	s := &sidebar{c: c}
	s.Places = places.New(places.Config[Place]{
		Metrics: c.cfg.Metrics, Name: locale.T().Get("contacts-places"),
		Show: func(p Place) {
			if p != c.place() {
				c.show(p)
			}
		},
		Activate: func() { c.panes.CloseSidebar() },
		Menu: func(at widget.Widget) []widget.MenuItem {
			return keymap.Items(locale.T(), c, at, []action{c.actions.newGroup, c.actions.renameGroup, c.actions.deleteGroup},
				[]action{c.actions.newBook, c.actions.addFolder, c.actions.renameBook, c.actions.usual, c.actions.removeBook}, []action{c.actions.importFiles, c.actions.exportPlace}, []action{c.actions.accounts, c.actions.settings})
		},
		Takes: s.takes,
		Drop:  s.drop,
	})
	s.refresh()
	return s
}

// takes is what a place takes of what is dragged: a group and an address book
// people of the window, and an address book files of contacts too.
func (s *sidebar) takes(p Place, mimes []string) string {
	switch {
	case len(mimes) == 0:
		return ""
	case s.c.dragged != nil:
		if p.Kind == PlaceGroup && !s.c.groupReadOnly(contactsapi.GroupID(p.ID)) {
			return mimes[0]
		}
		return ""
	case p.Kind == PlaceBook && !s.c.bookReadOnly(contactsapi.BookID(p.ID)) && slices.Contains(mimes, mediatype.URIList):
		return mediatype.URIList
	}
	return ""
}

func (s *sidebar) drop(p Place, _ string, data []byte) {
	if ids := s.c.dragged; ids != nil {
		s.c.enlist(contactsapi.GroupID(p.ID), ids)
		return
	}
	s.c.importFiles(contactsapi.BookID(p.ID), transfer.FilePaths(transfer.ParseURIList(data)))
}

func (c *Client) groupReadOnly(id contactsapi.GroupID) bool {
	g, there := c.shelves.group(id)
	return !there || g.ReadOnly
}

func (c *Client) bookReadOnly(id contactsapi.BookID) bool {
	b, there := c.shelves.book(id)
	return !there || b.ReadOnly
}

func (s *sidebar) row(p Place, title string) places.Row[Place] {
	r := places.Row[Place]{Key: p, Icon: placeLooks[p.Kind].icon, Title: title}
	if p.Kind >= PlaceGroup {
		r.Heading = locale.T().Get(placeLooks[p.Kind].message)
	}
	return r
}

func counted(r places.Row[Place], message string, n int64) places.Row[Place] {
	r.Count, r.Said = shelllocale.Desktop().Integer(n), locale.T().Get(message, i18n.Int("count", n))
	return r
}

// refresh shows the groups and the address books there are now. The window goes
// to everyone from a place that is gone.
func (s *sidebar) refresh() {
	c, t := s.c, locale.T()
	plain := func(kind PlaceKind) places.Row[Place] {
		return s.row(Place{Kind: kind}, t.Get(placeLooks[kind].message))
	}
	rows := []places.Row[Place]{plain(PlaceAll), plain(PlaceDays)}
	if n := len(c.shelves.pairs); n > 0 {
		rows = append(rows, counted(plain(PlaceDuplicates), "contacts-pairs-count", int64(n)))
	}
	for _, g := range c.shelves.groups {
		rows = append(rows, counted(s.row(groupPlace(g.ID), g.Name), "contacts-people-count", int64(g.People)))
	}
	for _, b := range c.shelves.books {
		r := s.row(bookPlace(b.ID), b.Name)
		if mark, ok := standings[b.State]; ok {
			r.Mark, r.Why = mark.icon, cmp.Or(b.Error, t.Get(mark.message))
		}
		rows = append(rows, r)
	}
	if s.Become(rows) {
		if !s.Mark(c.place()) && c.shelves.books != nil {
			c.show(Place{})
			return
		}
		if c.list != nil {
			c.list.name()
		}
	}
}

// anchor is the place that is listed, for a question about it.
func (s *sidebar) anchor() widget.Boundser {
	if at, ok := s.Chosen(); ok && s.c.panes.SidebarShows() {
		return at
	}
	return s.c.list.add
}
