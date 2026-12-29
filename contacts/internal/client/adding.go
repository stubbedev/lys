package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// shortNameKind asks for no more of a name than most have.
var shortNameKind = func() *kind {
	k := *nameKind
	k.parts = make([]string, len(nameKind.parts))
	k.parts[namePartGiven], k.parts[namePartFamily] = nameKind.parts[namePartGiven], nameKind.parts[namePartFamily]
	return &k
}()

// formKinds are the kinds that the form of a new contact asks for, one of each.
var formKinds = []*kind{shortNameKind, organizationKind, emailKind, phoneKind}

// bookChoice is the address book that something new goes to.
type bookChoice struct {
	*widget.Button
	c  *Client
	to contactsapi.Book
}

// chooseBook is nil where there is no choice.
func (c *Client) chooseBook() (*bookChoice, contactsapi.BookID) {
	books := c.shelves.writable()
	to := contactsapi.Book{}
	if b, listed := c.listedBook(); listed && !b.ReadOnly {
		to = b
	} else if len(books) > 0 {
		to = books[0]
	}
	if len(books) < 2 {
		return nil, to.ID
	}
	text := widget.NewLabel(c.cfg.Face(styling.Body), "", 0)
	text.SetEllipsize(widget.EllipsizeEnd)
	b := &bookChoice{Button: widget.NewButton(text, 0, 0), c: c}
	b.AddClass(css.Outline)
	choose := func(to contactsapi.Book) {
		b.to = to
		said := locale.T().Get("contacts-add-to", i18n.Str("book", to.Name))
		text.SetText(said)
		b.SetAccessibleName(said)
	}
	choose(to)
	b.OnClick = func() {
		items := make([]widget.MenuItem, len(books))
		for i, book := range books {
			items[i] = widget.MenuItem{Label: book.Name, Kind: widget.ItemRadio, Checked: book.ID == b.to.ID, OnClick: func() { choose(book) }}
		}
		c.menuAt(b, items)
	}
	return b, to.ID
}

// destination is a choice of where to add to, and the buttons that do and that
// do not.
type destination struct {
	*widget.FlowBox
	choice *bookChoice
	only   contactsapi.BookID
	add    *widget.Button
}

func (c *Client) destination(verb string, add func(), leave func()) *destination {
	d := &destination{FlowBox: widget.NewWrapBox(c.cfg.Space(tokens.SpaceSM), c.cfg.Space(tokens.SpaceSM), widget.JustifyStart)}
	d.choice, d.only = c.chooseBook()
	d.add = c.textButton(verb, add, css.SuggestedAction)
	d.Append(d.add)
	if d.choice != nil {
		d.Append(d.choice)
	}
	d.Append(c.quietButton(locale.T().Get("contacts-cancel"), leave))
	return d
}

func (d *destination) book() contactsapi.BookID {
	if d.choice != nil {
		return d.choice.to.ID
	}
	return d.only
}

// form is a contact that is not there yet.
type form struct {
	*widget.Box
	p      *page
	known  contactsapi.Contact
	inputs []*inputs
	was    []detail
	to     *destination
	why    *widget.Label
	saving bool
	// done is that nothing in it is to be kept.
	done bool
}

func newForm(p *page, known contactsapi.Contact) *form {
	c, cfg, t := p.c, p.c.cfg, locale.T()
	v := &form{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0), p: p, known: known}
	title := widget.NewLabel(cfg.Face(styling.Title), c.actions.begin.Title(t), 0)
	title.AddClass(css.Title2)
	v.Append(title, false)
	for _, k := range formKinds {
		was := detail{parts: k.blank()}
		if all := k.read(known); len(all) > 0 {
			was = all[0]
		}
		parts := was.parts
		if k == shortNameKind {
			parts = typedName(parts, known.FullName)
		}
		in := c.inputs(k, parts, v.add, v.cancel)
		v.inputs, v.was = append(v.inputs, in), append(v.was, was)
		v.Append(in, false)
	}
	v.why = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	v.why.SetWrap(true)
	v.why.AddClass(css.Caption, css.Error)
	v.why.SetVisible(false)
	v.Append(v.why, false)
	v.to = c.destination(t.Get("contacts-add"), v.add, v.cancel)
	v.Append(v.to, false)
	return v
}

// leaveForm goes back to the list from something that was not added.
func (p *page) leaveForm() {
	p.clear()
	p.c.list.mark()
	p.c.panes.TurnTo(panes.List)
	p.c.focus(p.c.list.list)
}

func (*form) key() string                  { return "" }
func (*form) people() []contactsapi.CardID { return nil }
func (*form) refresh()                     {}

// leave keeps what was typed for as long as that is offered.
func (v *form) leave() {
	if v.done || !slices.ContainsFunc(v.inputs, (*inputs).changed) {
		return
	}
	v.p.c.cfg.Host.Offer(locale.T().Get("contacts-not-added"), locale.T().Get("contacts-go-back"), func() { v.p.show(v) })
}

// cancel leaves the form for good.
func (v *form) cancel() {
	v.done = true
	v.p.leaveForm()
}

func (v *form) first() widget.Widget {
	return v.inputs[0].first
}

func (v *form) refuse(why string) {
	v.why.SetText(why)
	v.why.SetVisible(true)
}

func (v *form) add() {
	if v.saving {
		return
	}
	made := v.known
	for i, in := range v.inputs {
		to := detail{parts: in.typed(), purpose: v.was[i].purpose}
		if !to.empty() && in.kind.refused != nil {
			if why := in.kind.refused(to.parts); why != "" {
				v.refuse(locale.T().Get(why))
				v.p.c.focus(in.first)
				return
			}
		}
		if err := in.kind.change(&made, v.was[i], to); err != nil {
			panic("contacts: a new contact is another already: " + err.Error())
		}
	}
	v.saving = true
	c, to := v.p.c, v.to.book()
	ask(c, func(ctx context.Context) (contactsapi.Changed, error) { return c.cfg.Service.AddContact(ctx, to, made) }, func(done contactsapi.Changed, err error) {
		v.saving = false
		if err != nil {
			c.cfg.Log.Printf("contacts: %v", err)
			v.refuse(reason(err))
			if v.p.view != view(v) {
				v.leave()
			}
			return
		}
		v.done = true
		if c.page.view == view(v) {
			c.page.open(done.Card)
		}
		c.page.takeKeyboard()
		c.changed(locale.T().Get("contacts-added"), done.Undo)
	})
}

// preview is contacts of a file, or of a code, before they are added.
type preview struct {
	*widget.Box
	to *destination
}

// previewed is how many of a file's contacts are shown in full.
const previewed = 20

func newPreview(p *page, file []byte, contacts []contactsapi.Contact) *preview {
	c, cfg, t := p.c, p.c.cfg, locale.T()
	v := &preview{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0)}
	title := widget.NewLabel(cfg.Face(styling.Title), t.Get("contacts-found-in-file", i18n.Int("count", int64(len(contacts)))), 0)
	title.SetWrap(true)
	title.AddClass(css.Title2)
	v.Append(title, false)
	v.to = c.destination(t.Get("contacts-add"), func() {
		to := v.to.book()
		c.importData(to, file, func() {
			p.leaveForm()
			c.show(bookPlaceOr(to))
		})
	}, p.leaveForm)
	v.Append(v.to, false)
	for i, contact := range contacts {
		if i == previewed {
			rest := widget.NewLabel(cfg.Face(styling.Body), t.Get("contacts-and-more", i18n.Int("count", int64(len(contacts)-previewed))), 0)
			rest.AddClass(css.DimLabel)
			v.Append(rest, false)
			break
		}
		v.Append(c.briefCard(contactsapi.Summary{ID: contactsapi.CardID(called(contact)), Name: called(contact)}, []contactsapi.Card{{Contact: contact}}), false)
	}
	return v
}

func bookPlaceOr(id contactsapi.BookID) Place {
	if id == "" {
		return Place{}
	}
	return bookPlace(id)
}

func (*preview) key() string                  { return "" }
func (*preview) people() []contactsapi.CardID { return nil }
func (*preview) refresh()                     {}
func (*preview) leave()                       {}
func (v *preview) first() widget.Widget       { return v.to.add }

// Begin begins a contact of who, of whom nothing may be known yet.
func (c *Client) Begin(who contactsapi.Mailbox) {
	known := contactsapi.Contact{FullName: who.Name}
	if who.Address != "" {
		known.Emails = []contactsapi.Field{{Value: who.Address}}
	}
	c.page.begin(known)
}

// shortList is names, of which those past the first few are only counted.
func shortList(names []string) string {
	const shown = 12
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return strings.Join(slices.Clone(names[:shown]), ", ") + " " + locale.T().Get("contacts-and-more", i18n.Int("count", int64(len(names)-shown)))
}

// called is what a contact of a file goes by.
func called(c contactsapi.Contact) string {
	for _, k := range []*kind{nameKind, nicknameKind, organizationKind, emailKind, phoneKind} {
		if all := k.read(c); len(all) > 0 {
			return k.reads(Config{}, all[0])
		}
	}
	return ""
}
