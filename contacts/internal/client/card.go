package client

import (
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// card is a person on the page, everything their cards say as one.
type card struct {
	*widget.Box
	c      *Client
	cfg    Config
	person contactsapi.Person
	fields []*field
	// head has the picture and the name, list the other fields, below what adds
	// one, and more what the other programs know of them.
	head, list, below *widget.Box
	more              *around
	// kept is where the cards are as the fields say it, and stale that a field was
	// typed in since they were built.
	kept  shelving
	stale bool
	// can are the names of the actions that does has.
	can []string
	// next is what the person became while something was typed, nil for nothing.
	next *contactsapi.Person
	// keyboard is that the keyboard is in the card, and at the field it is in, the
	// zero key for none.
	keyboard bool
	at       fieldKey
	// portrait is their picture, which the page is anchored at.
	portrait *portrait
	// does has the buttons of what one does with the person.
	does *widget.FlowBox
	// notices have the changes and the people that may be the same, which come
	// apart from the person.
	notices *widget.Box
	settles *widgets.BoxRows[notice, noticeKey]
}

// shelving is what the fields of a person show of the address books and groups.
type shelving struct {
	books   []string
	grouped bool
}

func (d *card) shelving(person contactsapi.Person) shelving {
	s := shelving{books: make([]string, len(person.Cards)), grouped: len(d.c.shelves.groups) > 0}
	for i, k := range person.Cards {
		s.books[i] = d.c.title(bookPlace(k.Book))
	}
	return s
}

func newCard(c *Client, person contactsapi.Person) *card {
	d := &card{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0), c: c, cfg: c.cfg}
	d.AddClass("contacts-card")
	d.more = newAround(c)
	d.head = widget.NewBox(widget.Column, 0, 0)
	d.does = widget.NewWrapBox(c.cfg.Space(tokens.SpaceSM), c.cfg.Space(tokens.SpaceSM), widget.JustifyStart)
	d.notices = widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0)
	d.settles = widgets.NewBoxRows(d.notices, notice.key, d.notice)
	d.list = widget.NewBox(widget.Column, c.cfg.Space(tokens.Space2XS), 0)
	d.below = widget.NewBox(widget.Column, 0, 0)
	for _, part := range []widget.Widget{d.head, d.does, d.notices, d.list, d.below, d.more.Box} {
		d.Append(part, false)
	}
	d.build(person)
	d.more.ask(person)
	return d
}

// typing reports that something is typed, or on its way to a card.
func (d *card) typing() bool { return slices.ContainsFunc(d.fields, (*field).typing) }

// refused reports something typed that was not taken.
func (d *card) refused() bool {
	return slices.ContainsFunc(d.fields, func(f *field) bool { return f.in != nil && !f.saving })
}

// become shows the person as they are now, and leaves the fields be where that is
// how they are. A field that is typed in stays as it is until that is settled.
func (d *card) become(person contactsapi.Person) {
	d.next = nil
	if d.typing() {
		d.next = &person
	}
	if !d.stale && reflect.DeepEqual(person, d.person) && reflect.DeepEqual(d.shelving(person), d.kept) {
		d.offer()
		d.shelved()
		return
	}
	addresses := mailboxes(person)
	asks := !slices.Equal(addresses, mailboxes(d.person))
	keyboard, at := d.keyboard, d.at
	d.build(person)
	if asks {
		d.more.ask(person)
	}
	in := max(0, slices.IndexFunc(d.fields, func(f *field) bool { return f.key() == at }))
	if !keyboard || d.fields[in].typing() {
		return
	}
	if w := widget.FirstFocusable(d.fields[in]); w != nil {
		d.c.focus(w)
		// A card is told of the keyboard only once it is laid out, and it may be
		// built anew before that.
		d.keyboard, d.at = true, d.fields[in].key()
	}
}

// settle shows what the person became while something was typed.
func (d *card) settle() {
	if d.next != nil {
		d.become(*d.next)
	}
}

// commit takes everything that is typed.
func (d *card) commit() {
	for _, f := range slices.Clone(d.fields) {
		f.commit()
	}
}

func (d *card) build(person contactsapi.Person) {
	typed := slices.DeleteFunc(slices.Clone(d.fields), func(f *field) bool { return !f.typing() })
	name := slices.IndexFunc(typed, func(f *field) bool { return f.kind == nameKind })
	d.person, d.fields, d.kept, d.stale = person, nil, d.shelving(person), false
	if name < 0 {
		d.head.Clear()
		d.head.Append(d.header(), false)
	} else {
		d.fields = append(d.fields, typed[name])
		typed = slices.Delete(typed, name, name+1)
	}
	d.offer()
	d.shelved()
	var below []*field
	for _, k := range kinds {
		var at []*field
		for _, f := range typed {
			if f.kind == k {
				at = append(at, f)
			}
		}
		for _, s := range saidOf(k, person.Cards) {
			if i := slices.IndexFunc(at, func(f *field) bool { return f.standsFor(s, person) }); i >= 0 {
				below = append(below, at[i])
				at = slices.Delete(at, i, i+1)
				continue
			}
			f := d.field(k, s)
			f.rest()
			below = append(below, f)
		}
		below = append(below, at...)
	}
	d.lay(below)
	d.below.Clear()
	d.below.Append(d.foot(), false)
}

// lay has the list show fields, those of them that it has already without
// taking the keyboard off them.
func (d *card) lay(fields []*field) {
	for _, w := range slices.Clone(d.list.Children()) {
		if !slices.ContainsFunc(fields, func(f *field) bool { return widget.Widget(f) == w }) {
			d.list.Remove(w)
		}
	}
	for i, f := range fields {
		if at := slices.Index(d.list.Children(), widget.Widget(f)); at >= 0 {
			d.list.Move(at, i)
		} else {
			d.list.InsertAt(i, f, false)
		}
	}
	d.fields = append(d.fields, fields...)
}

func (d *card) add(f *field) {
	d.fields = append(d.fields, f)
	d.list.Append(f, false)
}

func (d *card) drop(f *field) {
	d.fields = slices.DeleteFunc(d.fields, func(o *field) bool { return o == f })
	d.list.Remove(f)
}

// writable are the cards of the person that can be changed.
func (d *card) writable() []contactsapi.Card {
	return slices.DeleteFunc(slices.Clone(d.person.Cards), func(c contactsapi.Card) bool { return c.ReadOnly })
}

// newTo is the card that a new detail goes to.
func (d *card) newTo() []contactsapi.CardID {
	return []contactsapi.CardID{d.writable()[0].ID}
}

// from names the address books that cards are in, "" for a person of one card.
func (d *card) from(cards []contactsapi.Card) string {
	if len(d.person.Cards) < 2 || len(cards) == 0 {
		return ""
	}
	var names []string
	for _, c := range cards {
		if name := d.c.title(bookPlace(c.Book)); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return inBooks(names...)
}

// inBooks says that something is in the address books of names.
func inBooks(names ...string) string {
	return locale.T().Get("contacts-in-books", i18n.Int("count", int64(len(names))), i18n.Str("books", strings.Join(names, ", ")))
}

// header has the picture, the name and what the person does.
func (d *card) header() widget.Widget {
	cfg := d.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceMD), 0)
	d.portrait = newPortrait(d)
	line.AppendAligned(d.portrait, false, widget.AlignStart)
	name := d.field(nameKind, said{cards: d.person.Cards})
	if all := saidOf(nameKind, d.person.Cards); len(all) > 0 {
		name.said = all[0]
		name.said.cards = slices.DeleteFunc(slices.Clone(d.person.Cards), func(c contactsapi.Card) bool {
			return len(nameKind.read(c.Contact)) == 0 || nameKind.likeness(nameKind.read(c.Contact)[0]) != nameKind.likeness(name.said.detail)
		})
	}
	name.reading = func() widget.Widget { return d.headline(name) }
	name.rest()
	d.fields = append(d.fields, name)
	line.AppendAligned(name, true, widget.AlignCenter)
	return line
}

func (d *card) headline(f *field) widget.Widget {
	cfg := d.cfg
	column := widget.NewBox(widget.Column, 0, 0)
	name := widget.NewLabel(cfg.Face(styling.Title), personEntry(d.person.Summary).title, 0)
	name.SetWrap(true)
	name.AddClass(css.Title2)
	column.Append(name, false)
	var under []string
	for _, k := range []*kind{titleKind, organizationKind} {
		if all := saidOf(k, d.person.Cards); len(all) > 0 {
			under = append(under, all[0].parts[0])
		}
	}
	if text := i18n.Detail(under...); text != "" && text != name.Text() {
		does := widget.NewLabel(cfg.Face(styling.Body), text, 0)
		does.SetWrap(true)
		does.AddClass(css.DimLabel)
		column.Append(does, false)
	}
	if !f.writable() || len(d.writable()) == 0 {
		return column
	}
	b := widget.NewButton(column, 0, 0)
	b.AddClass(css.Ghost, "contacts-headline")
	b.SetTooltip(locale.T().Get("contacts-edit-name"))
	b.SetAccessibleName(locale.T().Get("contacts-edit-name") + ", " + name.Text())
	b.OnClick = func() { f.editFrom(typedName(f.said.parts, d.person.Name)) }
	return b
}

// typedName is the parts of a name to type in: a name that was never taken apart
// is all in one of them.
func typedName(parts []string, called string) []string {
	out := slices.Clone(parts)
	if !slices.ContainsFunc(out[:namePartFull], func(p string) bool { return p != "" }) {
		out[namePartGiven] = called
	}
	return out
}

// offer has the buttons of what one does with the person, once they are on the
// page.
func (d *card) offer() {
	var can []string
	apply := slices.DeleteFunc([]action{d.c.actions.write, d.c.actions.call, d.c.actions.video, d.c.actions.invite}, func(a action) bool { return !a.AppliesTo(d.c, nil) })
	for _, a := range apply {
		can = append(can, a.Name)
	}
	if slices.Equal(can, d.can) {
		return
	}
	d.can = can
	d.does.Clear()
	for _, a := range apply {
		d.does.Append(d.c.labelled(a, css.Outline))
	}
	d.does.SetVisible(d.does.Len() > 0)
}

// labelled is a button of an action by its icon and its name.
func (c *Client) labelled(a action, class string) *widget.Button {
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(c.cfg.Icon(a.Icon), false, widget.AlignCenter)
	line.AppendAligned(widget.NewLabel(c.cfg.Face(styling.Body), a.Title(locale.T()), 0), false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(class)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(a.Title(locale.T()))
	b.OnClick = func() { a.Run(c, b) }
	return b
}

// offers are the buttons of what there is to do about an empty view, the first
// what one most likely does.
func (c *Client) offers(actions []action) widget.Widget {
	line := widget.NewWrapBox(c.cfg.Space(tokens.SpaceSM), c.cfg.Space(tokens.SpaceSM), widget.JustifyCenter)
	for i, a := range actions {
		class := css.Outline
		if i == 0 {
			class = css.SuggestedAction
		}
		line.Append(c.labelled(a, class))
	}
	return line
}

// foot has the line that adds a field, and where the person is kept.
func (d *card) foot() widget.Widget {
	cfg, t := d.cfg, locale.T()
	column := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	if len(d.writable()) > 0 {
		b := d.c.iconLine(symbolic.Plus, t.Get("contacts-add-field"))
		b.OnClick = func() { d.c.menuAt(b, d.newFields()) }
		column.AppendAligned(b, false, widget.AlignStart)
		if len(d.c.shelves.groups) > 0 {
			g := d.c.iconLine(symbolic.Tag, d.c.actions.chooseGroups.Title(t))
			g.SetTooltip(d.c.actions.chooseGroups.Tooltip(t))
			g.OnClick = func() { d.c.chooseGroups(g) }
			column.AppendAligned(g, false, widget.AlignStart)
		}
	}
	for _, k := range d.person.Cards {
		b := d.c.iconLine(symbolic.BookUser, inBooks(d.c.title(bookPlace(k.Book))))
		b.OnClick = func() { d.c.menuAt(b, d.cardItems(k)) }
		column.AppendAligned(b, false, widget.AlignStart)
	}
	return column
}

// iconLine is a quiet button in the lines below the fields.
func (c *Client) iconLine(icon, text string) *widget.Button {
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(c.cfg.Icon(icon), false, widget.AlignCenter)
	label := widget.NewLabel(c.cfg.Face(styling.Body), text, 0)
	label.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(label, false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Ghost, "contacts-line")
	b.SetAccessibleName(text)
	return b
}

func (d *card) newFields() []widget.MenuItem {
	var items []widget.MenuItem
	for _, k := range kinds {
		if k.one && len(saidOf(k, d.person.Cards)) > 0 {
			continue
		}
		items = append(items, widget.MenuItem{Label: locale.T().Get(k.name), OnClick: func() {
			s := said{}
			if len(k.purposes) > 0 {
				s.purpose.Types = []string{k.purposes[0].typ}
			}
			f := d.field(k, s)
			d.add(f)
			f.edit()
		}})
	}
	return items
}

// cardItems are what is done with one card of the person.
func (d *card) cardItems(k contactsapi.Card) []widget.MenuItem {
	t := locale.T()
	var items []widget.MenuItem
	if !k.ReadOnly {
		for _, b := range d.c.shelves.writable() {
			if b.ID != k.Book {
				items = append(items, widget.MenuItem{Label: t.Get("contacts-move-to", i18n.Str("book", b.Name)), OnClick: func() { d.c.moveCard(k.ID, b) }})
			}
		}
	}
	if len(d.person.Cards) > 1 {
		items = append(items, widget.MenuItem{Label: t.Get("contacts-part"), OnClick: func() { d.c.part(k.ID) }})
		if !k.ReadOnly {
			items = append(items, widget.MenuItem{Label: t.Get("contacts-delete-card"), OnClick: func() { d.c.deleteCard(k.ID) }})
		}
	}
	return append(items, widget.MenuItem{Label: t.Get("contacts-show-book"), OnClick: func() { d.c.show(bookPlace(k.Book)) }})
}

// notice is something to be settled about the person: a change that did not go
// through, or that they and another may be the same.
type notice struct {
	text    string
	problem int64
	pair    contactsapi.Pair
}

type noticeKey struct {
	problem int64
	a, b    contactsapi.CardID
}

func (n notice) key() noticeKey { return noticeKey{n.problem, n.pair.A.ID, n.pair.B.ID} }

// shelved shows what is to be settled about the person.
func (d *card) shelved() {
	var all []notice
	has := func(id contactsapi.CardID) bool {
		return id != "" && slices.ContainsFunc(d.person.Cards, func(c contactsapi.Card) bool { return c.ID == id })
	}
	for _, p := range d.c.shelves.problems {
		if has(p.Card) || has(p.Copy) {
			all = append(all, notice{text: problemText(p, d.c.title(bookPlace(p.Book))), problem: p.ID})
		}
	}
	for _, p := range d.c.shelves.pairs {
		other := p.B
		if has(p.B.ID) {
			other = p.A
		} else if !has(p.A.ID) {
			continue
		}
		all = append(all, notice{text: locale.T().Get("contacts-maybe-same", i18n.Str("name", personEntry(other).title)), pair: p})
	}
	d.settles.Become(all)
	d.notices.SetVisible(len(all) > 0)
}

func (d *card) notice(n notice) widget.Widget {
	line := widget.NewBox(widget.Row, d.cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("contacts-notice")
	do := d.c.quietButton(locale.T().Get("contacts-compare"), func() { d.c.page.showEntries([]entry{pairEntry(n.pair)}) })
	if n.problem != 0 {
		line.AddClass(css.Warning)
		do = d.c.quietButton(locale.T().Get("contacts-settle"), func() { d.c.settle(n.problem) })
	}
	label := widget.NewLabel(d.cfg.Face(styling.Body), n.text, 0)
	label.SetWrap(true)
	line.AppendAligned(label, true, widget.AlignCenter)
	line.AppendAligned(do, false, widget.AlignCenter)
	return line
}

var problemMessages = map[contactsapi.ProblemKind]string{
	contactsapi.Refused: "contacts-problem-refused", contactsapi.Copied: "contacts-problem-copied",
	contactsapi.Revived: "contacts-problem-revived", contactsapi.Restored: "contacts-problem-restored",
}

func problemText(p contactsapi.Problem, book string) string {
	text := locale.T().Get(problemMessages[p.Kind], i18n.Str("book", book))
	if p.Text != "" {
		text += "\n" + p.Text
	}
	return text
}

// mailboxes are the addresses of a person to write to, the one to use first
// first.
func mailboxes(p contactsapi.Person) []string {
	all := saidOf(emailKind, p.Cards)
	slices.SortStableFunc(all, func(a, b said) int {
		switch {
		case a.purpose.Preferred == b.purpose.Preferred:
			return 0
		case a.purpose.Preferred:
			return -1
		default:
			return 1
		}
	})
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = s.parts[0]
	}
	return out
}

func (c *Client) moreButton(at widget.Widget) *widget.Button {
	return keymap.MenuButton(c.cfg.Metrics, symbolic.Ellipsis, locale.T().Get("contacts-more-actions"), func(*widget.Button) []widget.MenuItem {
		return keymap.Items(locale.T(), c, at, c.actions.person...)
	})
}
