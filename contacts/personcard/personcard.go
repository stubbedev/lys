// Package personcard shows who somebody is over their name in any window: how
// the contacts of the user know them, a mail to them, and their contact.
package personcard

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/called"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/faces"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// facePx and cardPx are the picture and the width of a card, rowFacePx the
	// picture of each of several, at scale 1.
	facePx    = 48
	rowFacePx = 28
	cardPx    = 300
	// mostShown is how many of several a card has rows for.
	mostShown = 8
)

// Book is what the contacts know of people; a contactsapi.Client has it.
type Book interface {
	called.Book
	faces.Pictures
	Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error)
}

// Window is the window of the contacts; a contactsapi.App asks it.
type Window interface {
	Open(ctx context.Context, id contactsapi.CardID, token string) error
	New(ctx context.Context, who contactsapi.Mailbox, token string) error
}

// Host is the window the cards are shown in.
type Host interface {
	offloop.Loop
	Toast(text string, undo func())
}

// Config is what Cards are made of.
type Config struct {
	widgets.Metrics
	Book   Book
	Window Window
	Host   Host
	// Life is for how long the contacts are asked.
	Life context.Context
	Log  *log.Logger
	// Write begins a mail to somebody; nil offers none.
	Write func(who contactsapi.Mailbox)
}

// Cards are the cards over the names in a window.
type Cards struct {
	cfg   Config
	faces *faces.Faces
	// floating is the card of the last who was rested on or opened, nil before
	// any, and of who that is. asked counts whom it was wanted of: an answer
	// about an earlier one comes too late.
	floating *widget.FloatingCard
	of       Who
	asked    int
}

// New is Cards that have asked for nobody yet.
func New(cfg Config) *Cards {
	return &Cards{cfg: cfg, faces: faces.New(faces.Config{Metrics: cfg.Metrics, Pictures: cfg.Book, Life: cfg.Life, Loop: cfg.Host, Log: cfg.Log})}
}

// Over is name, which stands for who, with their card over it: while the pointer
// rests on it or the keyboard is at it. Pressed it turns to their contact, of
// several to one that is chosen. It is name alone where nobody has an address.
func (c *Cards) Over(name widget.Widget, who ...contactsapi.Mailbox) widget.Widget {
	who = slices.DeleteFunc(slices.Clone(who), func(m contactsapi.Mailbox) bool { return m.Address == "" })
	if len(who) == 0 {
		return name
	}
	b := widget.NewButton(name, 0, 0)
	b.AddClass(css.Ghost, "person-name")
	if len(who) == 1 {
		b.OnClick = func() { c.turnTo(who[0]) }
	} else {
		b.OnClick = func() {
			items := make([]widget.MenuItem, len(who))
			for i, m := range who {
				items[i] = widget.MenuItem{Label: nameOf(m), OnClick: func() { c.turnTo(m) }}
			}
			widget.OpenMenu(b, b, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
		}
	}
	d := c.newCard(who)
	h := widget.NewHoverCard(b, d)
	h.OnWanted = d.renew
	return h
}

func nameOf(who contactsapi.Mailbox) string {
	if who.Name != "" {
		return who.Name
	}
	return who.Address
}

func keyOf(address string) string { return strings.ToLower(address) }

func (c *Cards) known(ctx context.Context, who []contactsapi.Mailbox) (map[string]contactsapi.Summary, error) {
	addresses := make([]string, len(who))
	for i, m := range who {
		addresses[i] = keyOf(m.Address)
	}
	found, err := c.cfg.Book.ByAddress(ctx, addresses)
	if err != nil {
		return nil, err
	}
	out := make(map[string]contactsapi.Summary, len(found))
	for _, k := range found {
		out[k.Address] = k.Summary
	}
	return out, nil
}

// turnTo shows the contact of who, or begins one for somebody new.
func (c *Cards) turnTo(who contactsapi.Mailbox) {
	c.ask(func(ctx context.Context) error {
		known, err := c.known(ctx, []contactsapi.Mailbox{who})
		if err != nil {
			return err
		}
		if s, ok := known[keyOf(who.Address)]; ok {
			return c.cfg.Window.Open(ctx, s.ID, "")
		}
		return c.cfg.Window.New(ctx, who, "")
	})
}

// ask does what asks the window of the contacts, and says where that fails.
func (c *Cards) ask(do func(ctx context.Context) error) {
	offloop.Call(c.cfg.Life, c.cfg.Host, dbusx.AnswerTimeout, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, do(ctx)
	}, func(_ struct{}, err error) {
		if err != nil {
			c.cfg.Log.Printf("the contact of somebody: %v", err)
			c.cfg.Host.Toast(Unanswered(), nil)
		}
	})
}

// Unanswered says that the window of the contacts does not answer.
func Unanswered() string { return locale.T().Get("contacts-elsewhere-failed") }

// OpenWords name what shows somebody in the window of the contacts.
func OpenWords() string { return locale.T().Get("contacts-open-person") }

// NoAddress says that there is nothing to write to somebody at.
func NoAddress() string { return locale.T().Get("contacts-no-address") }

// card is what stands over a name.
type card struct {
	*widget.Box
	c   *Cards
	who []contactsapi.Mailbox
}

func (c *Cards) newCard(who []contactsapi.Mailbox) *card {
	return &card{Box: c.newBox(), c: c, who: who}
}

func (c *Cards) newBox() *widget.Box {
	b := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0)
	b.AddClass("person-card")
	b.SetSizeRequest(c.cfg.Px(cardPx), -1)
	return b
}

// renew shows its people as the contacts have them now, and until they answer
// as they were shown last.
func (d *card) renew() {
	if len(d.Children()) == 0 {
		d.show(nil)
	}
	c, who := d.c, d.who[:min(len(d.who), mostShown)]
	offloop.Call(c.cfg.Life, c.cfg.Host, dbusx.AnswerTimeout, func(ctx context.Context) (map[string]contactsapi.Summary, error) {
		return c.known(ctx, who)
	}, func(known map[string]contactsapi.Summary, err error) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				c.cfg.Log.Printf("who %d addresses are of: %v", len(who), err)
			}
			return
		}
		d.show(known)
	})
}

// show has the card say what known has of its people, which is nil until the
// contacts answered.
func (d *card) show(known map[string]contactsapi.Summary) {
	d.Clear()
	c := d.c
	if len(d.who) == 1 {
		p := seen(d.who[0], known)
		c.one(d.Box, p, func() { c.turnTo(p.who) }, func() {})
		return
	}
	for _, m := range d.who[:min(len(d.who), mostShown)] {
		d.Append(c.line(seen(m, known).Summary, rowFacePx, m.Address), false)
	}
	if more := len(d.who) - mostShown; more > 0 {
		d.Append(c.quiet(locale.T().Get("contacts-and-more", i18n.Int("count", int64(more)))), false)
	}
}

// standing is what the contacts say of somebody.
type standing uint8

const (
	// unasked is somebody the contacts have not answered about.
	unasked standing = iota
	unlisted
	contact
)

// somebody is who a card is of: as the contacts have them, or as they call
// themselves, and where they are written to.
type somebody struct {
	contactsapi.Summary
	who contactsapi.Mailbox
	is  standing
}

// seen is who as known has them, which is nil until the contacts answered.
func seen(who contactsapi.Mailbox, known map[string]contactsapi.Summary) somebody {
	if s, ok := known[keyOf(who.Address)]; ok {
		return somebody{s, who, contact}
	}
	p := somebody{contactsapi.Summary{ID: contactsapi.CardID(keyOf(who.Address)), Name: nameOf(who)}, who, unlisted}
	if known == nil {
		p.is = unasked
	}
	return p
}

// one fills card with p and what one does with them: turn shows their contact,
// and before that or a mail begins done runs. It returns the first of the
// buttons, nil for none.
func (c *Cards) one(card *widget.Box, p somebody, turn, done func()) (first widget.Widget) {
	t := locale.T()
	card.Append(c.line(p.Summary, facePx, p.Organization, p.who.Address, p.Phone), false)
	does := widget.NewWrapBox(c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceXS), widget.JustifyStart)
	add := func(icon, says string, do func()) {
		b := c.button(icon, t.Get(says), func() {
			done()
			do()
		})
		does.Append(b)
		if first == nil {
			first = b
		}
	}
	if c.cfg.Write != nil && p.who.Address != "" {
		add(symbolic.Mail, "contacts-write", func() { c.cfg.Write(contactsapi.Mailbox{Name: p.Name, Address: p.who.Address}) })
	}
	switch p.is {
	case unasked:
	case unlisted:
		add(symbolic.User, "contacts-add-person", turn)
	case contact:
		add(symbolic.User, "contacts-open-person", turn)
	}
	card.Append(does, false)
	return first
}

// line is the picture of somebody beside their name and what else says who they
// are.
func (c *Cards) line(s contactsapi.Summary, side int, says ...string) widget.Widget {
	lines := widget.NewBox(widget.Column, 0, 0)
	name := widget.NewLabel(c.cfg.Face(styling.Body), s.Name, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	name.AddClass("person-card-name")
	lines.Append(name, false)
	for _, text := range says {
		if text != "" && text != s.Name {
			lines.Append(c.quiet(text), false)
		}
	}
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(c.faces.Of(s, side), false, widget.AlignCenter)
	line.AppendAligned(lines, true, widget.AlignCenter)
	return line
}

func (c *Cards) quiet(text string) *widget.Label {
	l := widget.NewLabel(c.cfg.Face(styling.Caption), text, 0)
	l.SetEllipsize(widget.EllipsizeEnd)
	l.AddClass(css.Caption, css.DimLabel)
	return l
}

func (c *Cards) button(icon, label string, do func()) *widget.Button {
	content := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), 0)
	content.AppendAligned(c.cfg.Icon(icon), false, widget.AlignCenter)
	content.AppendAligned(widget.NewLabel(c.cfg.Face(styling.Body), label, 0), false, widget.AlignCenter)
	b := widget.NewButton(content, 0, 0)
	b.AddClass(css.Outline, css.Small)
	b.OnClick = do
	return b
}
