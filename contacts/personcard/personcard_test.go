package personcard

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var (
	nora     = contactsapi.Mailbox{Name: "N. C.", Address: "Nora@example.org"}
	stranger = contactsapi.Mailbox{Name: "Sam Stranger", Address: "sam@example.net"}
)

// people are a card and what it reaches.
type people struct {
	*windowtest.Host
	cards *Cards
	book  *contactstest.Book
	desk  *contactstest.Desk
	log   *logtest.Log
	sheet *widget.Stylesheet
	wrote []contactsapi.Mailbox
}

func newPeople(t *testing.T, style func(*config.StylingConfig)) *people {
	t.Helper()
	treetest.BundledIcons(t)
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if style != nil {
		style(&conf.Styling)
	}
	life, end := context.WithCancel(t.Context())
	sheet := apptheme.New(conf).Sheet
	p := &people{
		Host: windowtest.New(t, sheet, end), sheet: sheet, desk: &contactstest.Desk{}, log: &logtest.Log{},
		book: contactstest.NewBook(contactsapi.Mailbox{Name: "Dr. Nora Castellanos", Address: "nora@example.org"}),
	}
	p.book.List("Dr. Nora Castellanos", "nora castellanos")
	p.cards = New(Config{
		Metrics: widgets.Metrics{Font: treetest.Font(t), Scale: float64(conf.Styling.Scale)},
		Book:    p.book, Window: p.desk, Host: p, Life: life, Log: log.New(p.log, "", 0),
		Write: func(who contactsapi.Mailbox) { p.wrote = append(p.wrote, who) },
	})
	return p
}

func (p *people) over(who ...contactsapi.Mailbox) *card {
	d := p.cards.newCard(who)
	p.Do(d.renew)
	return d
}

func (p *people) says(d *card) (out []string) {
	p.Run(func() { out = treetest.Labels(d) })
	return out
}

func (p *people) press(t *testing.T, root widget.Widget, name string) {
	t.Helper()
	p.Do(func() { treetest.Button(t, root, name).OnClick() })
}

func TestTheCardSaysWhoTheContactsKnow(t *testing.T) {
	p := newPeople(t, nil)
	for name, c := range map[string]struct {
		who   []contactsapi.Mailbox
		err   error
		says  []string
		wrote string
		asked []string
	}{
		"known":        {who: []contactsapi.Mailbox{nora}, says: []string{"Dr. Nora Castellanos", "Nora@example.org", "Write", "Open in Contacts"}},
		"a stranger":   {who: []contactsapi.Mailbox{stranger}, says: []string{"Sam Stranger", "sam@example.net", "Write", "Add to Contacts"}},
		"without name": {who: []contactsapi.Mailbox{{Address: "sam@example.net"}}, says: []string{"sam@example.net", "Write", "Add to Contacts"}},
		"several":      {who: []contactsapi.Mailbox{nora, stranger}, says: []string{"Dr. Nora Castellanos", "Nora@example.org", "Sam Stranger", "sam@example.net"}},
		"no contacts":  {who: []contactsapi.Mailbox{nora}, err: dbusx.ErrNotRunning, says: []string{"N. C.", "Nora@example.org", "Write"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPeople(t, nil)
			if c.err != nil {
				p.book.Hold(nil, c.err)
			}
			d := p.over(c.who...)
			if got := p.says(d); !slices.Equal(got, c.says) {
				t.Errorf("the card says %q, want %q", got, c.says)
			}
			if got := p.log.String(); got != "" {
				t.Errorf("it logged %q", got)
			}
		})
	}
	if d := p.over(nora); len(p.says(d)) != 4 {
		t.Error("a card renewed says it twice")
	}
}

func TestThePictureOfATitledPersonHasTheLettersOfTheirName(t *testing.T) {
	p := newPeople(t, nil)
	var got []string
	d := p.over(nora, stranger)
	p.Run(func() {
		for _, a := range treetest.All[*widget.Avatar](d) {
			got = append(got, a.Initials())
		}
	})
	if want := []string{"NC", "SS"}; !slices.Equal(got, want) {
		t.Errorf("the pictures say %q, want %q", got, want)
	}
}

func TestACardOfManyCountsTheRest(t *testing.T) {
	p := newPeople(t, nil)
	var who []contactsapi.Mailbox
	for i := range mostShown + 3 {
		who = append(who, contactsapi.Mailbox{Name: fmt.Sprint("Guest ", i), Address: fmt.Sprintf("guest%d@example.org", i)})
	}
	got := p.says(p.over(who...))
	if len(got) != 2*mostShown+1 || got[len(got)-1] != "and \u20683\u2069 more" {
		t.Errorf("a card of %d says %q", len(who), got)
	}
}

func TestTheCardWritesAndTurnsToTheContact(t *testing.T) {
	p := newPeople(t, nil)
	d := p.over(nora)
	p.press(t, d, "Write")
	if want := []contactsapi.Mailbox{{Name: "Dr. Nora Castellanos", Address: "Nora@example.org"}}; !slices.Equal(p.wrote, want) {
		t.Errorf("a mail begins to %v, want %v", p.wrote, want)
	}
	p.press(t, d, "Open in Contacts")
	p.press(t, p.over(stranger), "Add to Contacts")
	if got, want := p.desk.Asked(), []string{"open nora@example.org", "new Sam Stranger sam@example.net"}; !slices.Equal(got, want) {
		t.Errorf("the window was asked to %q, want %q", got, want)
	}
	p.desk.Fail(errors.New("down"))
	p.press(t, d, "Open in Contacts")
	if got := p.Said().Text; got != "The other app does not answer" {
		t.Errorf("it says %q where the contacts do not answer", got)
	}
}

func TestANamePressedTurnsToTheContact(t *testing.T) {
	p := newPeople(t, nil)
	name := func(who ...contactsapi.Mailbox) widget.Widget {
		return p.cards.Over(widget.NewLabel(widget.TextFace{Font: p.cards.cfg.Font, Px: 14}, "Nora", 0), who...)
	}
	if _, plain := name(contactsapi.Mailbox{Name: "Nora"}).(*widget.Label); !plain {
		t.Error("a name without an address has a card")
	}
	one := name(nora)
	p.press(t, one, "Nora")
	several := name(nora, stranger)
	surface := p.Surface(several)
	p.Frames(several, 200, 40)
	p.press(t, several, "Nora")
	surface.Choose("Sam Stranger")
	if got, want := p.desk.Asked(), []string{"open nora@example.org", "new Sam Stranger sam@example.net"}; !slices.Equal(got, want) {
		t.Errorf("the window was asked to %q, want %q", got, want)
	}
}

func TestTheCardLaysOut(t *testing.T) {
	const width = 340
	goldens := windowtest.Goldens{"one-dark-100": true, "one-light-125": true, "several-light-100": true}
	for look, style := range map[string]func(*config.StylingConfig){
		"dark": func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark },
		"light": func(s *config.StylingConfig) {
			s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
		},
	} {
		for _, scale := range []config.ScaleFactor{1, 1.25, 2} {
			for kind, who := range map[string][]contactsapi.Mailbox{"one": {nora}, "several": {nora, stranger}} {
				name := fmt.Sprintf("%s-%s-%d", kind, look, int(scale*100))
				t.Run(name, func(t *testing.T) {
					p := newPeople(t, func(s *config.StylingConfig) {
						style(s)
						s.Scale = scale
					})
					d := p.over(who...)
					root := widget.NewBox(widget.Column, 0, 0)
					w, h := int(width*scale), 0
					p.Run(func() {
						root.SetElement("popover")
						root.AttachStylesheet(p.sheet)
						root.AppendAligned(d, false, widget.AlignStart)
						h = root.Measure(widget.Column, w).Nat
					})
					win := p.Frames(root, w, h)
					win.Within(name, d)
					if kind == "one" {
						p.Named(name, d)
					}
					win.Shot(goldens, name)
				})
			}
		}
	}
}
