package client

import (
	"context"
	"errors"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// view is what the page shows.
type view interface {
	widget.Widget
	// key is the row of the list that the view is of, "" for none.
	key() string
	// people are those that an action is about.
	people() []contactsapi.CardID
	// refresh has the view follow contacts that changed.
	refresh()
	// leave is done with the view: what is typed in it is taken.
	leave()
	// first is what the keyboard goes to.
	first() widget.Widget
}

// page has the person that is looked at, or whatever else is chosen.
type page struct {
	c     *Client
	root  *widget.Box
	back  *widget.Button
	alone *widget.Button
	more  *widget.Button
	// tools are the buttons of actions that are about somebody.
	tools []tool
	body  *widget.Scroll
	view  view
	// coming is the person that is being read, "" for none, and gen counts them.
	coming contactsapi.CardID
	gen    int
	// kept are those who were left with something typed that was not taken.
	kept map[contactsapi.CardID]*card
	// keyboard is that the view gets it as it comes.
	keyboard bool
}

// tool is a button and what it does.
type tool struct {
	*widget.Button
	does action
}

func newPage(c *Client) *page {
	p := &page{c: c, root: widget.NewBox(widget.Column, 0, 0), kept: map[contactsapi.CardID]*card{}}
	p.back, p.alone = c.iconButton(c.actions.back), c.iconButton(c.actions.alone)
	bar := c.toolbar()
	center := func(w widget.Widget) { bar.AppendAligned(w, false, widget.AlignCenter) }
	center(p.back)
	center(p.alone)
	bar.Append(widget.NewSpacer(0, 0), true)
	p.more = c.moreButton(p.root)
	for _, a := range []action{c.actions.chooseGroups, c.actions.shareCode} {
		b := c.iconButton(a)
		b.SetVisible(false)
		p.tools = append(p.tools, tool{b, a})
		center(b)
	}
	center(p.more)
	p.body = widget.NewScroll(widget.NewBox(widget.Column, 0, 0))
	p.body.VerticalOnly, p.body.FillX, p.body.FillY, p.body.ShowBars, p.body.Overlay = true, true, true, true, true
	p.root.AddClass("contacts-page")
	p.root.Append(bar, false)
	p.root.Append(p.body, true)
	p.lay(p.none())
	return p
}

// put shows v at its top.
func (p *page) put(v view) {
	p.gen++
	p.coming = ""
	p.view.leave()
	p.lay(v)
	for _, t := range p.tools {
		t.SetVisible(t.does.AppliesTo(p.c, nil))
	}
	if d := p.card(); d != nil {
		d.offer()
	}
	p.name()
	if p.keyboard {
		p.takeKeyboard()
	}
}

// show turns the window to v.
func (p *page) show(v view) {
	p.put(v)
	p.c.list.mark()
	p.c.panes.TurnTo(panes.Page)
	p.takeKeyboard()
}

func (p *page) lay(v view) {
	p.view = v
	pad := p.c.cfg.Space(tokens.SpaceLG)
	room := widget.NewBox(widget.Column, 0, 0)
	room.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad})
	room.Append(v, true)
	p.body.SetChild(widget.NewClamp(p.c.cfg.Px(pageWidth), room))
	p.body.SetOffset(0, 0)
}

func (p *page) name() {
	title := locale.T().Get("contacts-title")
	if d := p.card(); d != nil && d.person.Name != "" {
		title = d.person.Name
	}
	p.c.cfg.Host.SetTitle(title)
}

// card is the person that is shown, nil for anything else and while another is on
// their way.
func (p *page) card() *card {
	if p.coming != "" {
		return nil
	}
	v, ok := p.view.(*personView)
	if !ok {
		return nil
	}
	return v.card
}

func (p *page) key() string {
	if p.coming != "" {
		return string(p.coming)
	}
	return p.view.key()
}

// people are those that an action is about.
func (p *page) people() []contactsapi.CardID {
	if p.coming != "" {
		return []contactsapi.CardID{p.coming}
	}
	return p.view.people()
}

func (p *page) vacant() bool {
	_, none := p.view.(*noView)
	return none && p.coming == ""
}

// clear shows that nobody is chosen.
func (p *page) clear() { p.put(p.none()) }

func (p *page) refresh() { p.view.refresh() }

// shelved has the person say what is to be settled about them.
func (p *page) shelved() {
	if d := p.card(); d != nil && !d.typing() {
		d.become(d.person)
	}
}

// open shows a person.
func (p *page) open(id contactsapi.CardID) {
	if string(id) == p.key() {
		return
	}
	p.view.leave()
	p.gen++
	gen := p.gen
	p.coming = id
	p.read(id, func() bool { return gen == p.gen }, func(person contactsapi.Person) {
		d, kept := p.kept[person.ID]
		if kept {
			delete(p.kept, person.ID)
			d.become(person)
		} else {
			d = newCard(p.c, person)
		}
		p.put(&personView{p: p, card: d})
	})
}

// keep has what was typed of a person that was left, and was not taken, be there
// when they are opened again.
func (p *page) keep(d *card) {
	id := d.person.ID
	p.kept[id] = d
	p.c.cfg.Host.Offer(locale.T().Get("contacts-not-saved", i18n.Str("name", personEntry(d.person.Summary).title)), locale.T().Get("contacts-go-back"), func() { p.c.Open(id) })
}

func (p *page) read(id contactsapi.CardID, wanted func() bool, then func(contactsapi.Person)) {
	ask(p.c, func(ctx context.Context) (contactsapi.Person, error) { return p.c.cfg.Service.Person(ctx, id) }, func(person contactsapi.Person, err error) {
		if !wanted() {
			return
		}
		switch {
		case errors.Is(err, contactsapi.ErrNoSuchPerson):
			p.clear()
			p.c.list.mark()
		case err != nil:
			p.coming = ""
			p.c.failed(locale.T().Get("contacts-read-failed"), err, func() { p.open(id) })
		default:
			then(person)
		}
	})
}

// showEntries shows what is chosen in the list: one person, two who may be the
// same, or how many there are.
func (p *page) showEntries(entries []entry) {
	switch {
	case len(entries) == 0:
		p.clear()
	case len(entries) > 1:
		p.put(newSeveral(p, entries))
	case len(entries[0].who) == 2:
		if entries[0].key != p.key() {
			p.put(newPairView(p, entries[0]))
		}
	default:
		p.open(entries[0].who[0].ID)
	}
}

// takeKeyboard has the keyboard in the view, or in the one that comes once it is
// there.
func (p *page) takeKeyboard() {
	p.keyboard = p.coming != ""
	if !p.keyboard {
		if w := p.view.first(); w != nil {
			p.c.focus(w)
		}
	}
}

// anchor is the button of the actions, for a question about who is shown.
func (p *page) anchor() widget.Boundser {
	if p.c.panes.PageShows() {
		return p.more
	}
	return p.c.list.anchor()
}

// at is where a menu of an action done at w opens.
func (p *page) at(w widget.Widget) widget.Boundser {
	if b, ok := w.(*widget.Button); ok {
		return b
	}
	return p.anchor()
}

// noView is that nobody is chosen.
type noView struct{ *widget.StatusPage }

func (p *page) none() view {
	return &noView{widgets.EmptyState(p.c.cfg.Face(styling.Body), symbolic.Users, locale.T().Get("contacts-none-open"), locale.T().Get("contacts-none-open-detail", i18n.Str("key", newKeys[0].Label())))}
}

func (*noView) key() string                  { return "" }
func (*noView) people() []contactsapi.CardID { return nil }
func (*noView) refresh()                     {}
func (*noView) leave()                       {}
func (*noView) first() widget.Widget         { return nil }

// personView is a person.
type personView struct {
	*card
	p *page
}

func (v *personView) key() string                  { return string(v.person.ID) }
func (v *personView) people() []contactsapi.CardID { return []contactsapi.CardID{v.person.ID} }
func (v *personView) first() widget.Widget         { return widget.FirstFocusable(v.fields[0]) }

// FocusMoved implements widget.FocusObserver. The fields have said already
// whether it is them.
func (v *personView) FocusMoved(_, to widget.Widget) {
	v.keyboard = to != nil && widget.DescendsFrom(to, v)
	if !slices.ContainsFunc(v.fields, func(f *field) bool { return to != nil && widget.DescendsFrom(to, f) }) {
		v.at = fieldKey{}
	}
}

// leave takes what is typed.
func (v *personView) leave() {
	v.commit()
	if v.refused() {
		v.p.keep(v.card)
	}
}

func (v *personView) refresh() {
	still := func() bool { return v.p.view == v }
	v.p.read(v.person.ID, still, func(person contactsapi.Person) {
		v.become(person)
		v.p.name()
	})
}

// several is more than one who are selected in the list.
type several struct {
	*widget.Box
	p       *page
	entries []entry
}

func newSeveral(p *page, entries []entry) *several {
	c, cfg := p.c, p.c.cfg
	v := &several{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0), p: p, entries: entries}
	const facesShown = 8
	ids := v.people()
	row := widget.NewWrapBox(cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceXS), widget.JustifyStart)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		for _, w := range e.who {
			if len(names) < facesShown {
				row.Append(c.faces.of(w, pairFace))
			}
			names = append(names, personEntry(w).title)
		}
	}
	v.Append(row, false)
	title := widget.NewLabel(cfg.Face(styling.Title), locale.T().Get("contacts-people-count", i18n.Int("count", int64(len(ids)))), 0)
	title.AddClass(css.Title2)
	v.Append(title, false)
	who := widget.NewLabel(cfg.Face(styling.Body), shortList(names), 0)
	who.SetWrap(true)
	who.AddClass(css.DimLabel)
	v.Append(who, false)
	actions := widget.NewWrapBox(cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceSM), widget.JustifyStart)
	for _, a := range []action{c.actions.write, c.actions.invite, c.actions.chooseGroups, c.actions.join, c.actions.export, c.actions.delete} {
		actions.Append(c.labelled(a, css.Outline))
	}
	v.Append(actions, false)
	return v
}

func (*several) key() string { return "" }
func (v *several) people() []contactsapi.CardID {
	var out []contactsapi.CardID
	for _, e := range v.entries {
		for _, id := range e.ids() {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}
func (*several) refresh() {}
func (*several) leave()   {}
func (v *several) first() widget.Widget {
	return widget.FirstFocusable(v.Box)
}

// pairView is two who may be the same, side by side.
type pairView struct {
	*widget.Box
	p    *page
	pair entry
	join *widget.Button
}

func newPairView(p *page, pair entry) *pairView {
	c, cfg, t := p.c, p.c.cfg, locale.T()
	v := &pairView{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0), p: p, pair: pair}
	title := widget.NewLabel(cfg.Face(styling.Title), t.Get("contacts-same-person"), 0)
	title.SetWrap(true)
	title.AddClass(css.Title2)
	v.Append(title, false)
	why := widget.NewLabel(cfg.Face(styling.Body), pair.detail, 0)
	why.SetWrap(true)
	why.AddClass(css.DimLabel)
	v.Append(why, false)
	both := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0)
	v.Append(both, false)
	v.join = c.textButton(t.Get("contacts-join-two"), c.join, css.SuggestedAction)
	apart := c.textButton(t.Get("contacts-keep-apart"), func() { c.keepApart(pair.who[0].ID, pair.who[1].ID) }, css.Outline)
	buttons := widget.NewWrapBox(cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceSM), widget.JustifyStart)
	buttons.Append(v.join)
	buttons.Append(apart)
	v.Append(buttons, false)
	note := widget.NewLabel(cfg.Face(styling.Caption), t.Get("contacts-join-detail"), 0)
	note.SetWrap(true)
	note.AddClass(css.Caption, css.DimLabel)
	v.Append(note, false)
	ask(c, func(ctx context.Context) ([]contactsapi.Person, error) { return cfg.Service.Persons(ctx, pair.ids()) }, func(all []contactsapi.Person, err error) {
		if err != nil {
			c.failed(t.Get("contacts-read-failed"), err, func() { p.put(newPairView(p, pair)) })
			return
		}
		for _, person := range all {
			both.Append(c.briefCard(person.Summary, person.Cards), false)
		}
	})
	return v
}

func (v *pairView) key() string                  { return v.pair.key }
func (v *pairView) people() []contactsapi.CardID { return v.pair.ids() }
func (*pairView) refresh()                       {}
func (*pairView) leave()                         {}
func (v *pairView) first() widget.Widget         { return v.join }

// briefCard is what cards say of one person, to read alone.
func (c *Client) briefCard(who contactsapi.Summary, cards []contactsapi.Card) widget.Widget {
	cfg := c.cfg
	text := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	name := widget.NewLabel(cfg.Face(styling.Body), personEntry(who).title, 0)
	name.SetWrap(true)
	name.AddClass(css.Heading)
	text.Append(name, false)
	for _, k := range kinds {
		for _, s := range saidOf(k, cards) {
			line := widget.NewLabel(cfg.Face(styling.Body), k.reads(cfg, s.detail), 0)
			line.SetWrap(true)
			line.SetTooltip(k.purposeName(s.purpose))
			text.Append(line, false)
		}
	}
	for _, k := range cards {
		if k.Book != "" {
			in := widget.NewLabel(cfg.Face(styling.Caption), locale.T().Get("contacts-from", i18n.Str("book", c.title(bookPlace(k.Book)))), 0)
			in.AddClass(css.Caption, css.DimLabel)
			text.Append(in, false)
		}
	}
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceMD), cfg.Space(tokens.SpaceMD))
	line.AddClass("contacts-brief")
	line.AppendAligned(c.faces.of(who, pairFace), false, widget.AlignStart)
	line.AppendAligned(text, true, widget.AlignStart)
	return line
}

// begin is the form of a new contact, of what is known already.
func (p *page) begin(known contactsapi.Contact) {
	p.show(newForm(p, known))
}

// preview shows contacts that came from elsewhere, before they are added.
func (p *page) preview(file []byte, contacts []contactsapi.Contact) {
	p.show(newPreview(p, file, contacts))
}
