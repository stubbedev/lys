package client

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// said is one detail of a person, and the cards that say it.
type said struct {
	detail
	cards []contactsapi.Card
}

func (s said) ids() []contactsapi.CardID {
	var out []contactsapi.CardID
	for _, c := range s.cards {
		if !c.ReadOnly {
			out = append(out, c.ID)
		}
	}
	return out
}

// saidOf is what the cards of a person say of k, what several say alike once.
func saidOf(k *kind, cards []contactsapi.Card) []said {
	var out []said
	for _, c := range cards {
		for _, d := range k.read(c.Contact) {
			at := slices.IndexFunc(out, func(s said) bool { return k.likeness(s.detail) == k.likeness(d) })
			if at < 0 {
				out = append(out, said{detail: d})
				at = len(out) - 1
			}
			if n := len(out[at].cards); n == 0 || out[at].cards[n-1].ID != c.ID {
				out[at].cards = append(out[at].cards, c)
			}
		}
	}
	return out
}

// field is one detail on the card: it is read, and typed in place.
type field struct {
	*widget.Box
	card *card
	kind *kind
	said said
	// reading is what it shows while it is not typed in, and shown what it was
	// made of, nil while it is.
	reading func() reading
	shown   any
	in      *inputs
	saving  bool
}

// reading is how a field reads: all that build shows, which compares, and build.
type reading struct {
	shows any
	build func() widget.Widget
}

// fieldKey tells the fields of a card apart from one version of it to the next.
type fieldKey struct {
	kind *kind
	like string
}

// typing reports that the field is typed in, or on its way to a card.
func (f *field) typing() bool { return f.in != nil || f.saving }

// standsFor reports whether s, of the person as they are now, is the detail that
// is typed over in f, or what became of it meanwhile.
func (f *field) standsFor(s said, person contactsapi.Person) bool {
	if f.said.empty() {
		return false
	}
	if f.kind.likeness(s.detail) == f.kind.likeness(f.said.detail) {
		return true
	}
	return slices.ContainsFunc(person.Cards, func(c contactsapi.Card) bool {
		if !slices.ContainsFunc(f.said.cards, func(o contactsapi.Card) bool { return o.ID == c.ID }) {
			return false
		}
		now := replaced(f.kind, f.said, c.Contact)
		return !now.empty() && f.kind.likeness(now) == f.kind.likeness(s.detail)
	})
}

func (f *field) key() fieldKey { return fieldKey{f.kind, f.kind.likeness(f.said.detail)} }

// field is a detail of the person, with none yet for one that is to be typed.
func (c *card) field(k *kind, s said) *field {
	if s.parts == nil {
		s.parts = k.blank()
	}
	f := &field{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0), card: c, kind: k, said: s}
	f.AddClass("contacts-field")
	f.reading = f.line
	return f
}

// rest has the field read as the detail is, and leaves it be where it does.
func (f *field) rest() {
	f.in, f.saving = nil, false
	now := f.reading()
	if f.shown == now.shows {
		return
	}
	f.Clear()
	f.Append(now.build(), false)
	f.shown = now.shows
}

// content is what the field shows itself in: the line it reads as, or the inputs.
func (f *field) content() widget.Widget { return f.Children()[0] }

// writable reports a detail that some card that can be changed has, or that is
// to be added.
func (f *field) writable() bool { return f.said.empty() || len(f.said.ids()) > 0 }

// lineShows is what the line of a detail says.
type lineShows struct {
	label, text, from string
	doable, writable  bool
}

func (f *field) line() reading {
	shows := lineShows{
		label: f.kind.purposeName(f.said.purpose), text: f.kind.reads(f.card.cfg, f.said.detail), from: f.card.from(f.said.cards),
		doable: f.kind.doable(f.said.detail), writable: f.writable(),
	}
	return reading{shows, func() widget.Widget { return f.lineOf(shows) }}
}

func (f *field) lineOf(shows lineShows) widget.Widget {
	c, cfg := f.card, f.card.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(f.label(), false, widget.AlignBaseline)
	line.AppendAligned(f.value(shows), true, widget.AlignBaseline)
	if shows.doable {
		name := locale.T().Get(f.kind.does.name)
		do := widget.NewButton(cfg.Icon(f.kind.does.icon), 0, 0)
		do.AddClass(css.Ghost, css.Icon, css.Small)
		do.SetTooltip(name)
		do.SetAccessibleName(name + ", " + strings.ReplaceAll(shows.text, "\n", ", "))
		do.OnClick = func() { c.c.does(f.kind, f.said.detail) }
		line.AppendAligned(do, false, widget.AlignStart)
	}
	return line
}

// value is text to read, and to click on to type in.
func (f *field) value(shows lineShows) widget.Widget {
	cfg := f.card.cfg
	label := widget.NewLabel(cfg.Face(styling.Body), shows.text, 0)
	label.SetWrap(true)
	column := widget.NewBox(widget.Column, 0, 0)
	column.Append(label, false)
	if shows.from != "" {
		where := widget.NewLabel(cfg.Face(styling.Caption), shows.from, 0)
		where.AddClass(css.Caption, css.DimLabel)
		where.SetEllipsize(widget.EllipsizeEnd)
		column.Append(where, false)
	}
	name := locale.T().Get(f.kind.name) + ": " + strings.ReplaceAll(shows.text, "\n", ", ")
	if !shows.writable {
		column.SetAccessibleName(name)
		column.AddClass("contacts-value")
		return column
	}
	b := widget.NewButton(column, 0, 0)
	b.AddClass(css.Ghost, "contacts-value")
	b.SetTooltip(locale.T().Get("contacts-edit"))
	b.SetAccessibleName(name)
	b.OnClick = f.edit
	return b
}

// purposeName is what a detail is for, in words.
func (k *kind) purposeName(p contactsapi.Purpose) string {
	if p.Label != "" {
		return p.Label
	}
	for _, one := range k.purposes {
		if one.typ != "" && slices.Contains(p.Types, one.typ) {
			return locale.T().Get(one.name)
		}
	}
	return locale.T().Get(k.name)
}

// label says what the detail is for, which is chosen from a menu where there is
// a choice.
func (f *field) label() widget.Widget {
	cfg := f.card.cfg
	name := f.kind.purposeName(f.said.purpose)
	text := widget.NewLabel(cfg.Face(styling.Caption), name, 0)
	text.AddClass(css.Caption, css.DimLabel)
	text.SetEllipsize(widget.EllipsizeEnd)
	column := widget.NewBox(widget.Row, 0, 0)
	column.SetSizeRequest(cfg.Px(labelWidth), 0)
	column.SetMaximumSize(cfg.Px(labelWidth), 0)
	if f.kind.purposes == nil || !f.writable() {
		text.AddClass("contacts-label")
		column.Append(text, true)
		return column
	}
	b := widget.NewButton(text, 0, 0)
	b.AddClass(css.Ghost, "contacts-label")
	b.SetTooltip(locale.T().Get("contacts-label"))
	b.SetAccessibleName(locale.T().Get("contacts-label") + ", " + name)
	b.OnClick = func() { f.card.c.menuAt(b, f.purposeItems()) }
	column.Append(b, true)
	return column
}

func (f *field) purposeItems() []widget.MenuItem {
	t := locale.T()
	is := f.said.purpose
	now := f.kind.purposeName(is)
	var items []widget.MenuItem
	for _, p := range f.kind.purposes {
		name := t.Get(p.name)
		items = append(items, widget.MenuItem{Label: name, Kind: widget.ItemRadio, Checked: name == now, OnClick: func() {
			to := contactsapi.Purpose{Preferred: is.Preferred, Types: slices.DeleteFunc(slices.Clone(is.Types), func(typ string) bool {
				return slices.ContainsFunc(f.kind.purposes, func(o purpose) bool { return o.typ == typ })
			})}
			if p.typ != "" {
				to.Types = append(to.Types, p.typ)
			}
			f.save(detail{parts: f.said.parts, purpose: to})
		}})
	}
	if !is.Preferred && len(saidOf(f.kind, f.card.person.Cards)) > 1 {
		items = append(items, widget.MenuSeparator(), widget.MenuItem{Label: t.Get("contacts-prefer"), OnClick: func() {
			to := is
			to.Preferred = true
			f.save(detail{parts: f.said.parts, purpose: to})
		}})
	}
	return append(items, widget.MenuSeparator(), widget.MenuItem{Label: t.Get("contacts-remove"), Icon: f.card.cfg.Icon(symbolic.Delete), OnClick: func() { f.save(detail{}) }})
}

// edit has the detail typed where it stands.
func (f *field) edit() { f.editFrom(f.said.parts) }

func (f *field) editFrom(parts []string) {
	c := f.card
	if f.in != nil {
		return
	}
	f.in = c.c.inputs(f.kind, parts, f.commit, f.leave)
	f.show("")
	c.c.focus(f.in.first)
	c.sits(f)
	if e, ok := f.in.first.(*widget.Entry); ok {
		e.SelectAll()
	}
}

// show has the inputs on show, with why they were not taken and what there is to
// do about that.
func (f *field) show(problem string, choices ...*widget.Button) {
	c, cfg, t := f.card, f.card.cfg, locale.T()
	f.Clear()
	f.shown = nil
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("contacts-editing")
	line.AppendAligned(f.label(), false, widget.AlignBaseline)
	column := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	column.Append(f.in, false)
	if problem != "" {
		why := widget.NewLabel(cfg.Face(styling.Caption), problem, 0)
		why.SetWrap(true)
		why.AddClass(css.Caption, css.Error)
		column.Append(why, false)
	}
	if len(choices) == 0 {
		choices = []*widget.Button{c.c.textButton(t.Get("contacts-done"), f.commit, css.SuggestedAction), c.c.quietButton(t.Get("contacts-cancel"), f.leave)}
	}
	buttons := widget.NewWrapBox(cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceXS), widget.JustifyStart)
	for _, b := range choices {
		buttons.Append(b)
	}
	column.Append(buttons, false)
	line.AppendAligned(column, true, widget.AlignBaseline)
	f.Append(line, false)
}

// FocusMoved implements widget.FocusObserver: what is typed is taken as the
// keyboard goes elsewhere in the window.
func (f *field) FocusMoved(from, to widget.Widget) {
	inside := to != nil && widget.DescendsFrom(to, f)
	if inside {
		f.card.sits(f)
	}
	if f.in != nil && from != nil && widget.DescendsFrom(from, f.in) && to != nil && !inside {
		f.commit()
	}
}

// leave goes back to what the detail was.
func (f *field) leave() {
	if f.saving {
		return
	}
	f.settled(detail{})
}

// settled is done with typing. A new detail that came to nothing is gone.
func (f *field) settled(now detail) {
	f.in, f.saving = nil, false
	if !now.empty() {
		f.said.detail = now
		f.card.at = f.key()
	}
	if f.said.empty() {
		f.card.drop(f)
	} else {
		f.rest()
	}
	f.card.settle()
}

// commit takes what is typed.
func (f *field) commit() {
	if f.saving || f.in == nil {
		return
	}
	to := detail{parts: f.in.typed(), purpose: f.said.purpose}
	if !f.in.changed() {
		f.leave()
		return
	}
	if !to.empty() && f.kind.refused != nil {
		if why := f.kind.refused(to.parts); why != "" {
			f.show(locale.T().Get(why))
			return
		}
	}
	f.save(to)
}

func (f *field) save(to detail) { f.saveOver(f.said.detail, to) }

// saveOver has the cards say to where they say from. What was typed stays on show
// until they do.
func (f *field) saveOver(from, to detail) {
	if f.saving {
		return
	}
	f.saving = true
	c, t := f.card.c, locale.T()
	ids := f.said.ids()
	if f.said.empty() {
		ids = f.card.newTo()
	}
	k := f.kind
	message := "contacts-changed"
	if to.empty() {
		message = "contacts-removed"
	}
	text := t.Get(message, i18n.Str("what", t.Get(k.name)))
	type outcome struct {
		undo   []contactsapi.Token
		theirs detail
	}
	var out outcome
	c.saves.Add(1)
	ask(c, func(ctx context.Context) (outcome, error) {
		defer c.saves.Done()
		for _, id := range ids {
			undo, now, err := changeCard(ctx, c.cfg.Service, id, func(contact *contactsapi.Contact) error { return k.change(contact, from, to) })
			if err != nil {
				if errors.Is(err, errElsewhere) {
					out.theirs = replaced(k, f.said, now)
				}
				return out, err
			}
			if undo != "" {
				out.undo = append(out.undo, undo)
			}
		}
		return out, nil
	}, func(out outcome, err error) {
		f.saving = false
		if err == nil {
			f.settled(to)
			if len(out.undo) > 0 {
				c.changed(text, out.undo...)
			}
			return
		}
		if len(out.undo) > 0 {
			c.changed(text, out.undo...)
		}
		c.cfg.Log.Printf("contacts: %v", err)
		if f.in == nil {
			f.in = c.inputs(k, to.parts, f.commit, f.leave)
		}
		if errors.Is(err, errElsewhere) {
			f.elsewhere(out.theirs, to)
		} else {
			f.show(reason(err), c.textButton(t.Get("contacts-try-again"), func() { f.saveOver(from, to) }, css.SuggestedAction), c.quietButton(t.Get("contacts-cancel"), f.leave))
		}
		if c.page.card() != f.card {
			c.page.keep(f.card)
		}
	})
}

// elsewhere asks which of two is to stay: what was typed, or what the detail
// became meanwhile.
func (f *field) elsewhere(theirs, mine detail) {
	c, t := f.card.c, locale.T()
	text := t.Get("contacts-removed-elsewhere")
	if !theirs.empty() {
		text = t.Get("contacts-changed-elsewhere", i18n.Str("now", f.kind.reads(c.cfg, theirs)))
	}
	f.show(text, c.textButton(t.Get("contacts-keep-mine"), func() { f.saveOver(theirs, mine) }, css.SuggestedAction), c.quietButton(t.Get("contacts-take-theirs"), func() {
		f.said.detail = theirs
		f.leave()
	}))
}

// replaced is what a card says now in the place of s.
func replaced(k *kind, s said, now contactsapi.Contact) detail {
	for _, c := range s.cards {
		at := slices.IndexFunc(k.read(c.Contact), func(d detail) bool { return k.likeness(d) == k.likeness(s.detail) })
		all := k.read(now)
		if at >= 0 && at < len(all) && len(all) >= len(k.read(c.Contact)) {
			return all[at]
		}
	}
	if s.empty() && k.one {
		if all := k.read(now); len(all) > 0 {
			return all[0]
		}
	}
	return detail{}
}

// tries is how often a change is made anew over what a card became meanwhile.
const tries = 5

// changeCard makes a change of a card as it is now, and is what undoes it, "" for
// one that changes nothing. A change that fails has now, what the card says.
func changeCard(ctx context.Context, service Service, id contactsapi.CardID, change func(*contactsapi.Contact) error) (undo contactsapi.Token, now contactsapi.Contact, err error) {
	for range tries {
		var person contactsapi.Person
		if person, err = service.Person(ctx, id); err != nil {
			return "", now, err
		}
		at := slices.IndexFunc(person.Cards, func(c contactsapi.Card) bool { return c.ID == id })
		if at < 0 {
			return "", now, contactsapi.ErrNoSuchPerson
		}
		now = person.Cards[at].Contact
		to := now
		if err = change(&to); err != nil {
			return "", now, err
		}
		if reflect.DeepEqual(now, to) {
			return "", now, nil
		}
		var done contactsapi.Changed
		if done, err = service.ChangeContact(ctx, id, now, to); err == nil {
			return done.Undo, now, nil
		}
		if !errors.Is(err, contactsapi.ErrChanged) {
			return "", now, err
		}
	}
	return "", now, err
}
