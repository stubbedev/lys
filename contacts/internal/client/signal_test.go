package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vcard"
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

// contents are what each part of the card shows itself in, by its name.
func (hs *harness) contents() map[string]widget.Widget {
	out := map[string]widget.Widget{}
	hs.Run(func() {
		d := hs.c.page.card()
		out["picture"] = d.portrait
		for _, f := range d.fields {
			name := f.kind.name
			for n := 2; out[name] != nil; n++ {
				name = fmt.Sprint(f.kind.name, " ", n)
			}
			out[name] = f.content()
		}
		for _, w := range d.below.Children() {
			out[plain(widget.Describe(w).Name)] = w
		}
	})
	return out
}

// A change of a person makes again the parts of the card that say it, and those
// alone.
func TestAChangeOfAPersonMakesOnlyWhatSaysIt(t *testing.T) {
	hs := newHarness(t, few, setup{})
	for _, c := range []struct {
		name, who string
		change    func(*contactsapi.Contact)
		made      []string
		says      string
	}{
		{"a note", "Ana Silva", func(c *contactsapi.Contact) { c.Note = "Rows." }, []string{noteKind.name}, "Rows."},
		{"what a number is for", "Ana Silva", func(c *contactsapi.Contact) {
			c.Phones = slices.Clone(c.Phones)
			c.Phones[0].Purpose.Types = []string{vcard.Work}
		}, []string{phoneKind.name}, "Work"},
		{"another number", "Ana Silva", func(c *contactsapi.Contact) {
			c.Phones = append(slices.Clone(c.Phones), contactsapi.Field{Value: "+351 210 000 000"})
		}, []string{phoneKind.name + " 2"}, "+351 210 000 000"},
		{"the first group", "Ana Silva", func(c *contactsapi.Contact) { c.Categories = []string{"Rowers"} }, []string{"Groups…"}, "Rows."},
		{"another group", "Ana Silva", func(c *contactsapi.Contact) { c.Categories = []string{"Rowers", "Pilots"} }, nil, "Rows."},
		{"the name", "Ben Okafor", func(c *contactsapi.Contact) { c.FullName = "Ben Reis" }, []string{nameKind.name, "picture"}, "Ben Reis"},
	} {
		hs.opens(c.who)
		was := hs.contents()
		hs.contacts.elsewhere(c.who, c.change)
		hs.Do(hs.c.Changed)
		hs.says(c.says)
		var made []string
		for name, w := range hs.contents() {
			if was[name] != w {
				made = append(made, name)
			}
		}
		if slices.Sort(made); !slices.Equal(made, c.made) {
			t.Errorf("%s: made again are %q, want %q", c.name, made, c.made)
		}
	}
}

// The keyboard is moved only off a field that is made again.
func TestTheKeyboardStaysInAFieldThatStays(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.follows()
	hs.opens("Ben Okafor")
	hs.Do(func() {
		widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowWidth, H: windowHeight})
		if err := hs.router.SetFocus(widget.FirstFocusable(hs.shown(emailKind))); err != nil {
			t.Fatal(err)
		}
		hs.Focused = nil
	})
	for _, c := range []struct {
		name   string
		change func(*contactsapi.Contact)
		moves  bool
	}{
		{"a note that comes", func(c *contactsapi.Contact) { c.Note = "Rows." }, false},
		{"another purpose of the address", func(c *contactsapi.Contact) {
			c.Emails = slices.Clone(c.Emails)
			c.Emails[0].Purpose.Types = []string{vcard.Work}
		}, true},
	} {
		hs.contacts.elsewhere("Ben Okafor", c.change)
		hs.Do(hs.c.Changed)
		hs.Run(func() {
			if moves := hs.Focused != nil; moves != c.moves {
				t.Errorf("%s: the keyboard is moved %v, want %v", c.name, moves, c.moves)
			}
			if at := hs.router.Focused(); at == nil || at != widget.FirstFocusable(hs.shown(emailKind)) {
				t.Errorf("%s: the keyboard is in a %T", c.name, at)
			}
		})
	}
}
