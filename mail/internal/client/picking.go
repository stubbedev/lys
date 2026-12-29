package client

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// rowID tells a row from the others in the list, the zero one from all.
type rowID struct {
	id    int64
	child bool
}

func (r msgRow) rowID() rowID { return rowID{r.ID, r.child} }

// messageRow is a message in the list, with buttons for what is done to it most
// while it is the one the user is at.
type messageRow struct {
	*widget.Box
	m        *messageList
	r        msgRow
	controls *widget.Box
}

// RowHovered implements widget.RowHoverer.
func (r *messageRow) RowHovered(on bool) {
	switch {
	case on:
		r.m.hovered, r.m.keyed = r.r.rowID(), false
	case r.m.hovered == r.r.rowID():
		r.m.hovered = rowID{}
	}
	r.m.offer()
}

// DragsAt implements widget.DragHandler: a message is dragged from anywhere on
// it, selected or not.
func (*messageRow) DragsAt(widget.Point) bool { return true }

func (r *messageRow) offer(on bool) {
	if on == r.controls.Visible() {
		return
	}
	r.controls.SetVisible(on)
	if on && len(r.controls.Children()) == 0 {
		r.m.aimed(r.r, func() {
			for _, a := range r.m.quick() {
				b := keymap.Button(r.m.c.cfg.Metrics, locale.T(), r.m.c, a)
				do := b.OnClick
				b.OnClick = func() { r.m.aimed(r.r, do) }
				r.controls.Append(b, false)
			}
		})
		r.controls.Append(r.m.moreButton(r.pick), false)
	}
}

// pick selects the row, so that the menu is about it.
func (r *messageRow) pick() {
	at := slices.IndexFunc(r.m.rows.All(), func(o msgRow) bool { return o.rowID() == r.r.rowID() })
	if at >= 0 && !slices.Contains(r.m.list.Selection(), at) {
		r.m.list.Select(at)
	}
}

// offering is the row that offers what is done to it: the one selected while the
// keyboard is in the list, else the one under the pointer.
func (m *messageList) offering() rowID {
	switch {
	case m.several():
		return rowID{}
	case m.keyed:
		r, _ := m.one()
		return r.rowID()
	}
	return m.hovered
}

func (m *messageList) offer() {
	at := m.offering()
	m.list.EachRow(func(w widget.Widget) {
		if r, ok := w.(*messageRow); ok {
			r.offer(r.r.rowID() == at)
		}
	})
}

// offers are the actions for messages. The list is handed them, as they are what
// it does themselves.
type offers struct {
	open, mark, share, away          []action
	archive, trash, purge, move, one action
}

func everyOffer() offers {
	return offers{
		open:    []action{showAction, replyAction, replyAllAction, forwardAction},
		mark:    []action{readAction, flagAction},
		share:   []action{copyLinkAction, eventAction, todoAction},
		away:    []action{moveAction, archiveAction, trashAction, deleteAction},
		archive: archiveAction, trash: trashAction, purge: deleteAction, move: moveAction, one: unselectAction,
	}
}

// quick are the actions with a button of their own.
func (m *messageList) quick() []action {
	p, _ := m.c.picked()
	switch {
	case m.c.allIn(p, mailapi.RoleTrash):
		return []action{m.can.purge}
	case m.c.allIn(p, mailapi.RoleArchive):
		return []action{m.can.trash}
	}
	return []action{m.can.archive, m.can.trash}
}

// menu is everything that can be done with what is selected.
func (m *messageList) menu() []widget.MenuItem {
	groups := [][]action{m.can.open, m.can.mark, m.can.share, m.can.away}
	if m.several() {
		groups = [][]action{m.can.mark, m.can.away}
	}
	return keymap.Items(locale.T(), m.c, m.list, groups...)
}

func (m *messageList) moreButton(before func()) *widget.Button {
	var b *widget.Button
	b = iconButton(m.c.cfg.Icon(symbolic.Ellipsis), locale.T().Get("mail-more"), func() {
		at := b.Bounds()
		before()
		widget.OpenMenu(m.list, widget.AtPoint(widget.Point{X: at.X, Y: at.Y + at.H}), m.c.cfg.Face(styling.Body), m.menu(), widget.MenuOptions{Gap: widget.PopoverGap()})
	})
	return b
}

// picksBar is what stands over the list while several messages are selected.
func (m *messageList) picksBar() *widget.Box {
	cfg, t := m.c.cfg, locale.T()
	var offers []*widget.Button
	for _, a := range append(m.quick(), m.can.move) {
		offers = append(offers, keymap.Button(cfg.Metrics, t, m.c, a))
	}
	return m.c.toolbar(keymap.Button(cfg.Metrics, t, m.c, m.can.one), m.counted, append(offers, m.moreButton(func() {}))...)
}

// pointed has a right click select the row it is on, so that the menu there is
// about it.
func (m *messageList) pointed(row int, e widget.PointerEvent) bool {
	if e.Button != evdev.BTNRight {
		return false
	}
	if row >= 0 && !slices.Contains(m.list.Selection(), row) {
		m.list.Select(row)
	}
	return row < 0
}

// aimed does something to r, whatever is selected.
func (m *messageList) aimed(r msgRow, do func()) {
	m.aim = &r
	defer func() { m.aim = nil }()
	do()
}

// targets are the rows an action is done to.
func (m *messageList) targets() []msgRow {
	if m.aim != nil {
		return []msgRow{*m.aim}
	}
	var out []msgRow
	for _, i := range m.list.Selection() {
		if r, ok := m.rows.At(i); ok {
			out = append(out, r)
		}
	}
	return out
}

// picked are messages that something is done to, and the folders they are in.
type picked struct {
	ids  []int64
	from []Source
}

func (c *Client) picked() (picked, bool) {
	m := c.messages
	var p picked
	for _, r := range m.targets() {
		ids := []int64{r.ID}
		if m.view == Threaded && r.thread() && !r.child {
			ids = m.cur.thread(r.Thread)
		}
		for _, id := range ids {
			s, ok := m.cur.summary(id)
			if !ok || slices.Contains(p.ids, id) {
				continue
			}
			p.ids = append(p.ids, id)
			if src := FolderOf(s.Account, s.Folder); !slices.Contains(p.from, src) {
				p.from = append(p.from, src)
			}
		}
	}
	return p, len(p.ids) > 0
}

// accounts are those the messages are in.
func (p picked) accounts() []string {
	var out []string
	for _, src := range p.from {
		if !slices.Contains(out, src.Account()) {
			out = append(out, src.Account())
		}
	}
	return out
}

// allIn reports whether the messages are all in folders of a role.
func (c *Client) allIn(p picked, role mailapi.Role) bool {
	return len(p.from) > 0 && !slices.ContainsFunc(p.from, func(src Source) bool { return c.folderRole(src) != role })
}

// destinations are the folders the messages can all move to: those that each of
// their accounts has, without the one they are all in.
func (c *Client) destinations(p picked) []mailapi.Folder {
	accounts := p.accounts()
	return slices.DeleteFunc(slices.SortedFunc(slices.Values(c.folders[accounts[0]]), folderOrder), func(f mailapi.Folder) bool {
		return !slices.ContainsFunc(p.from, func(src Source) bool { return src.Folder() != f.Name }) ||
			slices.ContainsFunc(accounts, func(account string) bool {
				return !slices.ContainsFunc(c.folders[account], func(o mailapi.Folder) bool { return o.Name == f.Name })
			})
	})
}

// drag has the messages selected dragged: as links to where links are taken, as
// files to where those are, and as their subjects to whoever takes text.
func (c *Client) drag() *widget.DragContent {
	p, ok := c.picked()
	if !ok {
		return nil
	}
	rows := c.messages.targets()
	subjects := make([]string, len(rows))
	for i, r := range rows {
		subjects[i] = subject(r.Subject)
	}
	c.dragged = &p
	return &widget.DragContent{Content: transfer.Merge(
		transfer.Later(mediatype.TitledLink, func() ([]byte, error) { return c.linksTo(rows) }),
		transfer.Later(mediatype.URIList, func() ([]byte, error) { return c.filesOf(rows) }),
		transfer.Text(strings.Join(subjects, "\n")),
	), OnDone: func(transfer.Action) { c.dragged = nil }}
}

// takes is the type a folder takes of what is dragged, "" for nothing: messages
// of its own account that are not in it. It asks for their text, which is there
// at once, as a folder needs none of it.
func (c *Client) takes(src Source, mimes []string) string {
	p := c.dragged
	if p == nil || src.Unified() || slices.Contains(p.from, src) || !slices.Equal(p.accounts(), []string{src.Account()}) {
		return ""
	}
	return transfer.Pick(transfer.TextMimes(), func(kind string) bool { return slices.Contains(mimes, kind) })
}

func (c *Client) dropped(on Source) {
	if p := c.dragged; p != nil {
		c.dragged = nil
		c.moveInto(*p, on.Folder())
	}
}
