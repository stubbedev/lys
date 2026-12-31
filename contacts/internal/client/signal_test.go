package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ui/widget"
)

// shows are the parts of the card that is open: its fields, what is done with
// the person, what is to be settled and where they are kept.
func (hs *harness) shows() (out []widget.Widget) {
	hs.t.Helper()
	hs.Run(func() {
		d := hs.c.page.card()
		for _, f := range d.fields {
			out = append(out, f)
		}
		out = append(append(out, d.does.Children()...), d.notices.Children()...)
		out = append(append(out, d.head.Children()...), d.below.Children()...)
	})
	return out
}

func TestTheCardStaysWhileThePersonDoes(t *testing.T) {
	hs := newHarness(t, twins, setup{})
	hs.opens("Finn Berg")
	was := hs.shows()
	for name, change := range map[string]func(){
		"nothing":                    func() {},
		"another address book comes": func() { hs.contacts.adds("Family") },
	} {
		change()
		hs.Do(hs.c.Changed)
		if now := hs.shows(); !slices.Equal(now, was) {
			t.Errorf("%s: the card is made again", name)
		}
	}
	hs.contacts.elsewhere("Finn Berg", func(c *contactsapi.Contact) { c.Note = "Rows." })
	hs.Do(hs.c.Changed)
	if slices.Equal(hs.shows(), was) {
		t.Error("the card does not follow the person")
	}
	hs.says("Rows.")
}

// What was typed gives way to what the cards say, also when that is what they
// said before.
func TestWhatWasTypedGivesWayToTheCards(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	before := hs.reads()
	f := hs.field(emailKind)
	hs.Do(func() { f.settled(detail{parts: []string{"typed@example.org"}}) })
	hs.says("typed@example.org")
	hs.Do(hs.c.Changed)
	if got := hs.reads(); !slices.Equal(got, before) {
		t.Errorf("the page says %q, want %q", got, before)
	}
}

func TestANoticeGoesAloneFromTheCard(t *testing.T) {
	hs := newHarness(t, twins, setup{})
	hs.opens("Finn Berg")
	hs.says("Finn Berg may be the same person")
	d := hs.c.page.card()
	fields := slices.Clone(d.fields)
	hs.Do(func() { hs.c.shelves.pairs = nil; hs.c.page.shelved() })
	if got := hs.reads(); slices.Contains(got, "Finn Berg may be the same person") {
		t.Errorf("the page says %q", got)
	}
	if !slices.Equal(d.fields, fields) {
		t.Error("the fields are made again")
	}
}
