package personcard

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/ui/widget"
)

func (p *people) text() (*widget.Label, *windowtest.Surface) {
	text := widget.NewLabel(p.cards.cfg.Face(styling.Body), "ask @nora", 0)
	surface := p.Surface(text)
	p.Frames(text, 200, 40)
	return text, surface
}

func (p *people) shown(s *windowtest.Surface) (out [][]string) {
	p.Run(func() {
		for _, w := range s.Shown {
			out = append(out, treetest.Labels(w))
		}
	})
	return out
}

func TestACardOpensOverSomebodyInAText(t *testing.T) {
	known := []string{"Dr. Nora Castellanos", "nora@example.org", "Write", "Open in Contacts"}
	for name, c := range map[string]struct {
		who  Who
		err  error
		says []string
		logs bool
	}{
		"a contact":                             {who: Contact("nora@example.org"), says: known},
		"a contact that is gone":                {who: Contact("gone")},
		"a contact while the contacts are away": {who: Contact("nora@example.org"), err: dbusx.ErrNotRunning},
		"a contact the contacts fail at":        {who: Contact("nora@example.org"), err: errors.New("down"), logs: true},
		"an address":                            {who: Address(contactsapi.Mailbox{Address: "nora@example.org"}), says: known},
		"a stranger":                            {who: Address(stranger), says: []string{"Sam Stranger", "sam@example.net", "Write", "Add to Contacts"}},
		"an address unasked":                    {who: Address(stranger), err: dbusx.ErrNotRunning, says: []string{"Sam Stranger", "sam@example.net", "Write"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPeople(t, nil)
			if c.err != nil {
				p.book.Hold(nil, c.err)
			}
			text, surface := p.text()
			p.Do(func() { p.cards.Open(text, text, c.who) })
			got := p.shown(surface)
			if c.says == nil && len(got) != 0 || c.says != nil && (len(got) != 1 || !slices.Equal(got[0], c.says)) {
				t.Errorf("open are %q, want %q", got, c.says)
			}
			if logged := p.log.String(); (logged != "") != c.logs || c.logs && !strings.Contains(logged, "down") {
				t.Errorf("it logged %q, want a word of the failure: %v", logged, c.logs)
			}
		})
	}
}

func TestAnAnswerAboutSomebodyLeftOpensNothing(t *testing.T) {
	p := newPeople(t, nil)
	text, surface := p.text()
	p.Do(func() {
		p.cards.Open(text, text, Contact("nora@example.org"))
		p.cards.Close()
	})
	if got := p.shown(surface); len(got) != 0 {
		t.Errorf("open is %q after the card was closed", got)
	}
	p.Do(func() {
		p.cards.Open(text, text, Contact("nora@example.org"))
		p.cards.Open(text, text, Address(stranger))
	})
	if got := p.shown(surface); len(got) != 1 || got[0][0] != "Sam Stranger" {
		t.Errorf("open are %q, want the last asked for alone", got)
	}
}

func TestTheCardOverATextClosesAsItTurnsToTheContact(t *testing.T) {
	p := newPeople(t, nil)
	text, surface := p.text()
	for _, press := range []string{"Open in Contacts", "Write"} {
		p.Do(func() { p.cards.Open(text, text, Contact("nora@example.org")) })
		var card widget.Widget
		p.Run(func() { card = surface.Shown[0] })
		p.press(t, card, press)
		if got := p.shown(surface); len(got) != 0 {
			t.Errorf("%s leaves %q open", press, got)
		}
	}
	if got, want := p.desk.Asked(), []string{"open nora@example.org"}; !slices.Equal(got, want) {
		t.Errorf("the window was asked to %q, want %q", got, want)
	}
	if want := []contactsapi.Mailbox{{Name: "Dr. Nora Castellanos", Address: "nora@example.org"}}; !slices.Equal(p.wrote, want) {
		t.Errorf("a mail begins to %v, want %v", p.wrote, want)
	}
}

func TestACardWithoutMailOffersNone(t *testing.T) {
	p := newPeople(t, nil)
	p.cards.cfg.Write = nil
	if got, want := p.says(p.over(nora)), []string{"Dr. Nora Castellanos", "Nora@example.org", "Open in Contacts"}; !slices.Equal(got, want) {
		t.Errorf("the card says %q, want %q", got, want)
	}
}
