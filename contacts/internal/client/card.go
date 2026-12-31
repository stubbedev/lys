package client

import (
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
	// fields are all of them, name first, which is there for as long as the card.
	fields []*field
	name   *field
	// head has the picture and the name, list the other fields, below what adds
	// one, and more what the other programs know of them.
	head, list, below *widget.Box
	more              *around
	foot              *widgets.KeptRows[footLine, footLine]
	// can are the names of the actions that does has.
	can []string
	// next is what the person became while something was typed, nil for nothing.
	next *contactsapi.Person
	// keyboard is that the keyboard is in the card, at the field it is in, the
	// zero key for none, and seat what that field showed itself in then.
	keyboard bool
	at       fieldKey
	seat     widget.Widget
	// portrait is their picture, which the page is anchored at, and pictured what
	// it was made of.
	portrait *portrait
	pictured portraitSource
	// does has the buttons of what one does with the person.
	does *widget.FlowBox
	// notices have the changes and the people that may be the same, which come
	// apart from the person.
	notices *widget.Box
	settles *widgets.BoxRows[notice, noticeKey]
}

func newCard(c *Client, person contactsapi.Person) *card {
	d := &card{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0), c: c, cfg: c.cfg}
	d.AddClass("contacts-card")
	d.more = newAround(c)
	d.head = widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
	d.name = d.field(nameKind, said{})
	d.name.reading = d.headline
	d.head.AppendAligned(d.name, true, widget.AlignCenter)
	d.does = widget.NewWrapBox(c.cfg.Space(tokens.SpaceSM), c.cfg.Space(tokens.SpaceSM), widget.JustifyStart)
	d.notices = widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0)
	d.settles = widgets.NewBoxRows(d.notices, notice.key, d.notice)
	d.list = widget.NewBox(widget.Column, c.cfg.Space(tokens.Space2XS), 0)
	d.below = widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
	d.foot = widgets.WholeRows(d.footRow)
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

// become shows the person as they are now, in the parts there are, of which those
// that show something else now are made again. A field that is typed in stays as it
// is until that is settled.
func (d *card) become(person contactsapi.Person) {
	d.next = nil
	if d.typing() {
		d.next = &person
	}
	asks := !slices.Equal(mailboxes(person), mailboxes(d.person))
	keyboard, at := d.keyboard, d.at
	d.build(person)
	if asks {
		d.more.ask(person)
	}
	if !keyboard || at == (fieldKey{}) {
		return
	}
	in := d.fields[max(0, slices.IndexFunc(d.fields, func(f *field) bool { return f.key() == at }))]
	if in.typing() || in.content() == d.seat {
		return
	}
	if w := widget.FirstFocusable(in); w != nil {
		d.c.focus(w)
		// A card is told of the keyboard only once it is laid out, and it may be
		// built anew before that.
		d.keyboard = true
		d.sits(in)
	}
}

// sits notes that the keyboard is in f.
func (d *card) sits(f *field) { d.at, d.seat = f.key(), f.content() }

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
	d.person = person
	d.picture()
	if !d.name.typing() {
		d.name.said = d.called()
		d.name.rest()
	}
	d.offer()
	d.shelved()
	held := slices.DeleteFunc(slices.Clone(d.fields), func(f *field) bool { return f == d.name })
	fields := []*field{d.name}
	for _, k := range kinds {
		var typed, read []*field
		for _, f := range held {
			switch {
			case f.kind != k:
			case f.typing():
				typed = append(typed, f)
			default:
				read = append(read, f)
			}
		}
		for _, s := range saidOf(k, person.Cards) {
			if i := slices.IndexFunc(typed, func(f *field) bool { return f.standsFor(s, person) }); i >= 0 {
				fields = append(fields, typed[i])
				typed = slices.Delete(typed, i, i+1)
				continue
			}
			f := d.field(k, s)
			if i := slices.IndexFunc(read, func(o *field) bool { return o.key() == f.key() }); i >= 0 {
				f = read[i]
				f.said = s
			}
			f.rest()
			fields = append(fields, f)
		}
		fields = append(fields, typed...)
	}
	d.fields = fields
	d.lay(fields[1:])
	d.below.SetChildren(d.foot.Of(d.footLines())...)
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

// portraitSource is what a portrait is made of.
type portraitSource struct {
	owner         contactsapi.CardID
	name, picture string
	writable      bool
}

// picture has the portrait be of the person as they are now.
func (d *card) picture() {
	who := d.person.Summary
	now := portraitSource{owner: who.ID, name: who.Untitled(), picture: who.Picture, writable: len(d.writable()) > 0}
	if d.portrait != nil {
		if now == d.pictured {
			return
		}
		d.head.Remove(d.portrait)
	}
	d.portrait, d.pictured = newPortrait(d), now
	d.head.InsertAligned(0, d.portrait, false, widget.AlignStart)
}

// called is the name of the person, and the cards that have it.
func (d *card) called() said {
	all := saidOf(nameKind, d.person.Cards)
	if len(all) == 0 {
		return said{detail: detail{parts: nameKind.blank()}, cards: d.person.Cards}
	}
	name := all[0]
	name.cards = slices.DeleteFunc(slices.Clone(d.person.Cards), func(c contactsapi.Card) bool {
		return len(nameKind.read(c.Contact)) == 0 || nameKind.likeness(nameKind.read(c.Contact)[0]) != nameKind.likeness(name.detail)
	})
	return name
}

// headlineShows is what the name says, and what the person does below it.
type headlineShows struct {
	name, does string
	writable   bool
}

func (d *card) headline() reading {
	shows := headlineShows{name: personEntry(d.person.Summary).title, writable: d.name.writable() && len(d.writable()) > 0}
	var under []string
	for _, k := range []*kind{titleKind, organizationKind} {
		if all := saidOf(k, d.person.Cards); len(all) > 0 {
			under = append(under, all[0].parts[0])
		}
	}
	if text := i18n.Detail(under...); text != shows.name {
		shows.does = text
	}
	return reading{shows, func() widget.Widget { return d.headlineOf(shows) }}
}

func (d *card) headlineOf(shows headlineShows) widget.Widget {
	cfg := d.cfg
	column := widget.NewBox(widget.Column, 0, 0)
	name := widget.NewLabel(cfg.Face(styling.Title), shows.name, 0)
	name.SetWrap(true)
	name.AddClass(css.Title2)
	column.Append(name, false)
	if shows.does != "" {
		does := widget.NewLabel(cfg.Face(styling.Body), shows.does, 0)
		does.SetWrap(true)
		does.AddClass(css.DimLabel)
		column.Append(does, false)
	}
	if !shows.writable {
		return column
	}
	b := widget.NewButton(column, 0, 0)
	b.AddClass(css.Ghost, "contacts-headline")
	b.SetTooltip(locale.T().Get("contacts-edit-name"))
	b.SetAccessibleName(locale.T().Get("contacts-edit-name") + ", " + shows.name)
	b.OnClick = func() { d.name.editFrom(typedName(d.name.said.parts, d.person.Name)) }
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

// footLine is a line below the fields: what it does, about which card, and what it
// says.
type footLine struct {
	does footDoes
	card contactsapi.CardID
	text string
}

type footDoes uint8

const (
	footAdds footDoes = iota
	footGroups
	footCard
)

// footLines are the line that adds a field, that of the groups, and where the
// person is kept.
func (d *card) footLines() []footLine {
	t := locale.T()
	var lines []footLine
	if len(d.writable()) > 0 {
		lines = append(lines, footLine{does: footAdds, text: t.Get("contacts-add-field")})
		if len(d.c.shelves.groups) > 0 {
			lines = append(lines, footLine{does: footGroups, text: d.c.actions.chooseGroups.Title(t)})
		}
	}
	for _, k := range d.person.Cards {
		lines = append(lines, footLine{does: footCard, card: k.ID, text: inBooks(d.c.title(bookPlace(k.Book)))})
	}
	return lines
}

func (d *card) footRow(l footLine) widget.Widget {
	icon := map[footDoes]string{footAdds: symbolic.Plus, footGroups: symbolic.Tag, footCard: symbolic.BookUser}[l.does]
	b := d.c.iconLine(icon, l.text)
	b.SetHAlign(widget.AlignStart)
	switch l.does {
	case footAdds:
		b.OnClick = func() { d.c.menuAt(b, d.newFields()) }
	case footGroups:
		b.SetTooltip(d.c.actions.chooseGroups.Tooltip(locale.T()))
		b.OnClick = func() { d.c.chooseGroups(b) }
	case footCard:
		b.OnClick = func() {
			at := slices.IndexFunc(d.person.Cards, func(k contactsapi.Card) bool { return k.ID == l.card })
			d.c.menuAt(b, d.cardItems(d.person.Cards[at]))
		}
	}
	return b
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
