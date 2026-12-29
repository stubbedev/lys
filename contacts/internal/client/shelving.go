package client

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/asking"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func askName[T any](c *Client, q asking.Name[T]) {
	q.Refused = reason
	asking.ForName(asking.Asker{Metrics: c.cfg.Metrics, Host: c.cfg.Host, Life: c.ctx, Timeout: callTimeout, Log: c.cfg.Log}, q)
}

func (c *Client) menuAt(anchor widget.Boundser, items []widget.MenuItem) {
	widget.OpenMenu(c.root, anchor, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

func (c *Client) listedGroup() (contactsapi.Group, bool) {
	p := c.place()
	g, there := c.shelves.group(contactsapi.GroupID(p.ID))
	return g, there && p.Kind == PlaceGroup
}

func (c *Client) listedBook() (contactsapi.Book, bool) {
	p := c.place()
	b, there := c.shelves.book(contactsapi.BookID(p.ID))
	return b, there && p.Kind == PlaceBook
}

// inBook goes on with the address book that a new thing goes to: the one that
// is listed, or the only one, and otherwise the one that is chosen of those that
// take any.
func (c *Client) inBook(anchor widget.Boundser, then func(contactsapi.BookID)) {
	books := c.shelves.writable()
	if b, listed := c.listedBook(); listed && !b.ReadOnly {
		then(b.ID)
		return
	}
	if len(books) < 2 {
		then("")
		return
	}
	items := make([]widget.MenuItem, len(books))
	for i, b := range books {
		items[i] = widget.MenuItem{Label: b.Name, OnClick: func() { then(b.ID) }}
	}
	c.menuAt(anchor, items)
}

func (c *Client) newGroup() { c.groupOf(c.side.anchor(), nil) }

// groupOf makes a group of people, who may be none.
func (c *Client) groupOf(anchor widget.Boundser, ids []contactsapi.CardID) {
	t := locale.T()
	c.inBook(anchor, func(in contactsapi.BookID) {
		askName(c, asking.Name[contactsapi.AddedGroup]{
			Anchor: anchor, Title: t.Get("contacts-new-group"), Verb: t.Get("contacts-create"),
			Answer: func(ctx context.Context, name string) (contactsapi.AddedGroup, error) {
				return c.cfg.Service.AddGroup(ctx, in, name, ids)
			},
			Done: func(name string, made contactsapi.AddedGroup) {
				c.changed(t.Get("contacts-group-made", i18n.Str("group", name)), made.Undo)
				if ids == nil {
					c.shelves.groups = append(slices.Clone(c.shelves.groups), contactsapi.Group{ID: made.ID, Book: in, Name: name})
					c.side.refresh()
					c.show(groupPlace(made.ID))
				}
			},
		})
	})
}

func (c *Client) renameGroup() {
	g, ok := c.listedGroup()
	if !ok {
		return
	}
	t := locale.T()
	askName(c, asking.Name[contactsapi.AddedGroup]{
		Anchor: c.side.anchor(), Title: t.Get("contacts-rename-group"), Verb: t.Get("contacts-rename"), Was: g.Name,
		Answer: func(ctx context.Context, name string) (contactsapi.AddedGroup, error) {
			return c.cfg.Service.RenameGroup(ctx, g.ID, name)
		},
		Done: func(name string, made contactsapi.AddedGroup) {
			at := slices.IndexFunc(c.shelves.groups, func(o contactsapi.Group) bool { return o.ID == g.ID })
			c.shelves.groups = slices.Clone(c.shelves.groups)
			c.shelves.groups[at].ID, c.shelves.groups[at].Name = made.ID, name
			c.remembered.Change(func(r *Remembered) { r.Place = groupPlace(made.ID) })
			c.side.refresh()
			c.show(groupPlace(made.ID))
			c.changed(t.Get("contacts-group-renamed", i18n.Str("group", name)), made.Undo)
		},
	})
}

func (c *Client) deleteGroup() {
	if g, ok := c.listedGroup(); ok {
		c.change(locale.T().Get("contacts-group-deleted", i18n.Str("group", g.Name)), func(ctx context.Context) (contactsapi.Token, error) {
			return c.cfg.Service.DeleteGroup(ctx, g.ID)
		}, nothing)
	}
}

// enlist puts people in a group.
func (c *Client) enlist(id contactsapi.GroupID, ids []contactsapi.CardID) {
	g, _ := c.shelves.group(id)
	c.change(locale.T().Get("contacts-in-group", i18n.Str("group", g.Name)), func(ctx context.Context) (contactsapi.Token, error) {
		return c.cfg.Service.SetMembers(ctx, id, ids, nil)
	}, nothing)
}

// release takes people out of a group.
func (c *Client) release(id contactsapi.GroupID, ids []contactsapi.CardID) {
	g, _ := c.shelves.group(id)
	c.change(locale.T().Get("contacts-out-of-group", i18n.Str("group", g.Name)), func(ctx context.Context) (contactsapi.Token, error) {
		return c.cfg.Service.SetMembers(ctx, id, nil, ids)
	}, nothing)
}

// chooseGroups asks which groups the people that are picked are in. One that not
// all of them are in takes the others too.
func (c *Client) chooseGroups(widget.Widget) {
	ids := c.picked()
	if len(ids) == 0 {
		return
	}
	anchor := c.page.anchor()
	ask(c, func(ctx context.Context) ([]contactsapi.Membership, error) {
		return c.cfg.Service.Memberships(ctx, ids)
	},
		func(in []contactsapi.Membership, err error) {
			if err != nil {
				c.failed(reason(err), err, func() { c.chooseGroups(nil) })
				return
			}
			var items []widget.MenuItem
			for _, g := range c.shelves.groups {
				if g.ReadOnly {
					continue
				}
				all := slices.Contains(in, contactsapi.Membership{Group: g.ID, People: int32(len(ids))}) //nolint:gosec // as many as were chosen by hand
				do := func() { c.enlist(g.ID, ids) }
				if all {
					do = func() { c.release(g.ID, ids) }
				}
				items = append(items, widget.MenuItem{Label: g.Name, Kind: widget.ItemCheck, Checked: all, OnClick: do})
			}
			if len(items) > 0 {
				items = append(items, widget.MenuSeparator())
			}
			items = append(items, widget.MenuItem{Label: locale.T().Get("contacts-new-group"), OnClick: func() { c.groupOf(anchor, ids) }})
			c.menuAt(anchor, items)
		})
}

func (c *Client) newBook() {
	t := locale.T()
	askName(c, asking.Name[contactsapi.AddedBook]{
		Anchor: c.side.anchor(), Title: t.Get("contacts-new-book"), Verb: t.Get("contacts-create"),
		Answer: func(ctx context.Context, name string) (contactsapi.AddedBook, error) {
			return c.cfg.Service.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Local, Name: name})
		},
		Done: func(name string, made contactsapi.AddedBook) {
			c.changed(t.Get("contacts-book-made", i18n.Str("book", name)), made.Undo)
		},
	})
}

func (c *Client) addFolder() {
	t := locale.T()
	c.cfg.Host.ChooseFolder(t.Get("contacts-add-folder"), func(path string) {
		c.change(t.Get("contacts-book-made", i18n.Str("book", filepath.Base(path))), func(ctx context.Context) (contactsapi.Token, error) {
			made, err := c.cfg.Service.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Folder, Place: path})
			return made.Undo, err
		}, nothing)
	})
}

func (c *Client) renameBook() {
	b, ok := c.listedBook()
	if !ok {
		return
	}
	t := locale.T()
	askName(c, asking.Name[contactsapi.Token]{
		Anchor: c.side.anchor(), Title: t.Get("contacts-rename-book"), Verb: t.Get("contacts-rename"), Was: b.Name,
		Answer: func(ctx context.Context, name string) (contactsapi.Token, error) {
			return c.cfg.Service.RenameBook(ctx, b.ID, name)
		},
		Done: func(name string, undo contactsapi.Token) {
			c.changed(t.Get("contacts-book-renamed", i18n.Str("book", name)), undo)
		},
	})
}

func (c *Client) makeUsual() {
	if b, ok := c.listedBook(); ok {
		c.change(locale.T().Get("contacts-book-usual", i18n.Str("book", b.Name)), func(ctx context.Context) (contactsapi.Token, error) {
			return c.cfg.Service.SetUsual(ctx, b.ID)
		}, nothing)
	}
}

func (c *Client) removeBook() {
	if b, ok := c.listedBook(); ok {
		c.change(locale.T().Get("contacts-book-removed", i18n.Str("book", b.Name)), func(ctx context.Context) (contactsapi.Token, error) {
			return c.cfg.Service.RemoveBook(ctx, b.ID)
		}, nothing)
	}
}
