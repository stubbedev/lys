package client

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/qrcode"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vcard"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheListShowsEveryoneOnceByName(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	hs.says("Ana Silva")
}

// A card keeps what it has and the window does not show, and an edit changes the
// one part that was typed, in every card that says it.
func TestAnEditChangesWhatWasTypedAndNothingElse(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ana Silva")
	hs.types(emailKind, "ana@new.example")
	hs.key(xkb.KeyReturn, 0)
	hs.says("ana@new.example")
	hs.said("Email changed")
	file, err := hs.contacts.Export(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(file, []byte("ana@new.example")); n != 2 || bytes.Contains(file, []byte("ana@example.org")) {
		t.Errorf("the address is in %d cards of\n%s", n, file)
	}
	for _, kept := range []string{"X-SHOE-SIZE:38", "TEL;TYPE=CELL:+351 912 345 678", "ana@work.example"} {
		if !bytes.Contains(file, []byte(kept)) {
			t.Errorf("%q is gone from\n%s", kept, file)
		}
	}
	hs.undoes()
	hs.says("ana@example.org")
	hs.Do(hs.c.history.Forward)
	hs.says("ana@new.example")
}

func TestEscLeavesAFieldAsItWas(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.types(emailKind, "nobody@example.org")
	hs.key(xkb.KeyEscape, 0)
	hs.says("ben@example.org")
	if got := hs.contacts.who("Ben Okafor").Email; got != "ben@example.org" {
		t.Errorf("Ben is at %q", got)
	}
}

func TestWhatIsNoAddressIsNotTaken(t *testing.T) {
	for _, tc := range []struct {
		kind       *kind
		typed, why string
	}{
		{emailKind, "ben", "An email address has an @ in it"},
	} {
		hs := newHarness(t, few, setup{})
		hs.opens("Ben Okafor")
		f := hs.types(tc.kind, tc.typed)
		hs.key(xkb.KeyReturn, 0)
		hs.says(tc.why)
		if f.in == nil || f.in.typed()[0] != tc.typed {
			t.Errorf("%s: what was typed is gone", tc.kind.name)
		}
	}
}

// A field never loses what was typed when the card changes meanwhile.
func TestWhatIsTypedSurvivesAChangeFromElsewhere(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	f := hs.types(emailKind, "ben@typed.example")
	hs.contacts.elsewhere("Ben Okafor", func(c *contactsapi.Contact) { c.Organization = "Mill" })
	hs.Do(hs.c.Changed)
	if hs.field(emailKind) != f || f.in == nil || f.in.typed()[0] != "ben@typed.example" {
		t.Fatal("what was typed is gone")
	}
	hs.key(xkb.KeyReturn, 0)
	hs.says("ben@typed.example")
	hs.says("Mill")
	if got := hs.contacts.who("Ben Okafor"); got.Email != "ben@typed.example" || got.Organization != "Mill" {
		t.Errorf("Ben is %+v", got.Summary)
	}
}

func TestTwoChangesOfOneFieldAreForThePersonToSettle(t *testing.T) {
	for _, tc := range []struct{ choose, want string }{{"Keep Mine", "ben@mine.example"}, {"Take the Other", "ben@theirs.example"}} {
		t.Run(tc.choose, func(t *testing.T) {
			hs := newHarness(t, few, setup{})
			hs.opens("Ben Okafor")
			hs.types(emailKind, "ben@mine.example")
			hs.contacts.elsewhere("Ben Okafor", func(c *contactsapi.Contact) {
				c.Emails = []contactsapi.Field{{Value: "ben@theirs.example"}}
			})
			hs.Do(hs.c.Changed)
			hs.key(xkb.KeyReturn, 0)
			hs.says("It was changed elsewhere meanwhile, to: ben@theirs.example")
			if got := hs.contacts.who("Ben Okafor").Email; got != "ben@theirs.example" {
				t.Errorf("%q was written unasked", got)
			}
			hs.press(hs.c.page.body, tc.choose)
			hs.says(tc.want)
			if got := hs.contacts.who("Ben Okafor").Email; got != tc.want {
				t.Errorf("Ben is at %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnotherWhoIsQuickerIsWrittenOver(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.contacts.before = func() {
		hs.contacts.elsewhere("Ben Okafor", func(c *contactsapi.Contact) { c.Title = "Miller" })
	}
	hs.types(emailKind, "ben@typed.example")
	hs.key(xkb.KeyReturn, 0)
	if got := hs.contacts.who("Ben Okafor"); got.Email != "ben@typed.example" || got.Cards[0].Contact.Title != "Miller" {
		t.Errorf("Ben is %+v", got)
	}
}

func TestWhatCannotBeSavedStaysToBeTriedAgain(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.contacts.refused = errors.New("the disk is full")
	hs.types(emailKind, "ben@typed.example")
	hs.key(xkb.KeyReturn, 0)
	hs.says("The change could not be made")
	hs.contacts.refused = nil
	hs.press(hs.c.page.body, "Try Again")
	hs.says("ben@typed.example")
	if got := hs.contacts.who("Ben Okafor").Email; got != "ben@typed.example" {
		t.Errorf("Ben is at %q", got)
	}
}

// Another person opens with what was typed taken, and what cannot be is there
// when one comes back.
func TestLeavingAPersonLosesNothingTyped(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.types(emailKind, "ben@typed.example")
	hs.opens("Cleo Marsh")
	hs.says("Cleo Marsh")
	if got := hs.contacts.who("Ben Okafor").Email; got != "ben@typed.example" {
		t.Errorf("Ben is at %q", got)
	}
	hs.opens("Ben Okafor")
	hs.types(emailKind, "no address")
	hs.opens("Cleo Marsh")
	hs.said("What you typed for Ben Okafor is not saved")
	hs.undoes()
	if f := hs.field(emailKind); f.in == nil || f.in.typed()[0] != "no address" {
		t.Error("what was typed is gone")
	}
}

func TestTheCardShowsAtOnceWhatIsUndone(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ana Silva")
	was := hs.field(emailKind).said.parts[0]
	hs.types(emailKind, "ana@typed.example")
	hs.key(xkb.KeyReturn, 0)
	phone := hs.field(phoneKind)
	number := phone.said.parts[0]
	hs.types(phoneKind, "+351 000")
	at := hs.Focused
	hs.undoes()
	if got := hs.field(emailKind); got.in != nil || got.said.parts[0] != was {
		t.Errorf("the address is %q, want %q", got.said.parts[0], was)
	}
	if got := hs.field(phoneKind); got != phone || got.in == nil || got.in.typed()[0] != "+351 000" || hs.Focused != at {
		t.Error("what was typed is gone, or the keyboard is elsewhere")
	}
	hs.Do(phone.leave)
	if got := hs.field(phoneKind); got.in != nil || got.said.parts[0] != number {
		t.Errorf("left as it was the number is %q, want %q", got.said.parts[0], number)
	}
}

func TestADetailThatIsTypedOverStandsForWhatBecameOfIt(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	was := hs.field(emailKind).said.parts[0]
	hs.types(emailKind, "ben@typed.example")
	hs.key(xkb.KeyReturn, 0)
	hs.types(emailKind, "ben@again.example")
	hs.undoes()
	hs.Run(func() {
		var shown []string
		for _, f := range hs.c.page.card().fields {
			if f.kind == emailKind {
				shown = append(shown, f.in.typed()[0])
			}
		}
		if !slices.Equal(shown, []string{"ben@again.example"}) {
			t.Errorf("the addresses shown are %q", shown)
		}
	})
	hs.Do(hs.field(emailKind).leave)
	if got := hs.field(emailKind).said.parts[0]; got != was {
		t.Errorf("left as it was the address is %q, want %q", got, was)
	}
}

func TestClosingTheWindowSavesWhatIsTyped(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.types(emailKind, "ben@typed.example")
	hs.Run(hs.c.Close)
	if got := hs.contacts.who("Ben Okafor").Email; got != "ben@typed.example" {
		t.Errorf("Ben is at %q", got)
	}
}

func TestADetailIsAddedLabelledAndRemoved(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Cleo Marsh")
	hs.press(hs.c.page.body, "Add…")
	hs.surface.Choose("Email")
	hs.Do(func() {
		at := slices.IndexFunc(hs.c.page.card().fields, func(f *field) bool { return f.in != nil })
		hs.c.page.card().fields[at].in.first.(*widget.Entry).SetText("cleo@example.org")
	})
	hs.key(xkb.KeyReturn, 0)
	hs.press(hs.c.page.body, "Kind, Home")
	hs.surface.Choose("Work")
	if got := hs.contacts.who("Cleo Marsh").Cards[0].Contact.Emails; len(got) != 1 || !slices.Equal(got[0].Purpose.Types, []string{"work"}) {
		t.Errorf("the addresses are %+v", got)
	}
	hs.press(hs.c.page.body, "Kind, Work")
	hs.surface.Choose("Remove")
	if got := hs.contacts.who("Cleo Marsh").Cards[0].Contact.Emails; len(got) != 0 {
		t.Errorf("the addresses are %+v", got)
	}
	hs.undoes()
	hs.says("cleo@example.org")
}

func TestABirthdayIsOfADayThereIs(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  contactsapi.Date
		fails bool
	}{
		{parts: []string{"29", "2", "", ""}, want: contactsapi.Date{Day: 29, Month: 2}},
		{parts: []string{"29", "2", "2024", ""}, want: contactsapi.Date{Day: 29, Month: 2, Year: 2024}},
		{parts: []string{"", "", "", "around Easter"}, want: contactsapi.Date{Text: "around Easter"}},
		{parts: []string{"29", "2", "2023", ""}, fails: true},
		{parts: []string{"31", "4", "", ""}, fails: true},
		{parts: []string{"3", "", "1980", ""}, fails: true},
		{parts: []string{"x", "2", "", ""}, fails: true},
	} {
		if got, err := dateOf(tc.parts); got != tc.want || (err != nil) != tc.fails {
			t.Errorf("%q is %+v, %v", tc.parts, got, err)
		}
	}
}

func TestAContactIsAdded(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.key('n', app.ModCtrl)
	form := func() *form { return hs.c.page.view.(*form) }
	hs.Do(func() {
		form().inputs[0].first.(*widget.Entry).SetText("Dee")
		form().inputs[2].first.(*widget.Entry).SetText("dee")
	})
	hs.key(xkb.KeyReturn, 0)
	hs.says("An email address has an @ in it")
	hs.Do(func() { form().inputs[2].first.(*widget.Entry).SetText("dee@example.org") })
	hs.key(xkb.KeyReturn, 0)
	hs.said("Contact added")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh", "Dee")
	hs.says("dee@example.org")
	hs.undoes()
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
}

func TestAContactThatWasNotAddedCanBeGoneBackTo(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.Do(func() { hs.c.Begin(contactsapi.Mailbox{Name: "Dee", Address: "dee@example.org"}) })
	hs.Do(func() { hs.c.page.view.(*form).inputs[1].first.(*widget.Entry).SetText("Mill") })
	hs.opens("Ben Okafor")
	hs.said("The contact was not added")
	hs.undoes()
	if v, ok := hs.c.page.view.(*form); !ok || v.inputs[1].typed()[0] != "Mill" || v.inputs[2].typed()[0] != "dee@example.org" {
		t.Error("what was typed is gone")
	}
}

func TestSearchingFindsAsOneTypes(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.Do(func() { hs.c.focus(hs.c.list.list) })
	hs.key('b', 0)
	hs.lists("Ben Okafor")
	hs.searches("harbour")
	hs.lists("Ana Silva")
	hs.searches("nobody at all")
	hs.lists()
	if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, "Nobody found") {
		t.Errorf("an empty search says %q", got)
	}
	hs.searches("")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
}

func TestAMistypedSearchSaysWhomItFound(t *testing.T) {
	hs := newHarness(t, few, setup{})
	line := hs.c.list.instead
	hs.searches("harborr")
	hs.lists("Ana Silva")
	if got := treetest.Labels(line); !line.Visible() || !slices.Equal(got, []string{shelllocale.InsteadOf("harbour")}) {
		t.Errorf("it says %q", got)
	}
	for _, words := range []string{"harbour", ""} {
		hs.searches("harborr")
		hs.searches(words)
		if line.Visible() {
			t.Errorf("for %q it says %q", words, treetest.Labels(line))
		}
	}
	hs.searches("arbour")
	hs.lists("Ana Silva")
}

// A detail of several parts is taken when the keyboard leaves it, and not on the
// way from one part to the next.
func TestTheKeyboardGoesThroughThePartsOfADetail(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	f := hs.field(nameKind)
	hs.Do(f.edit)
	hs.lay(windowWidth, windowHeight)
	router := &widget.Router{Root: hs.c.Root()}
	goes := func(to widget.Widget) {
		t.Helper()
		hs.Do(func() {
			if err := router.SetFocus(to); err != nil {
				t.Fatal(err)
			}
		})
	}
	var parts []*widget.Entry
	hs.Run(func() { parts = treetest.All[*widget.Entry](f.in) })
	goes(parts[1])
	hs.Do(func() { parts[1].SetText("Benjamin") })
	goes(parts[2])
	if f.in == nil {
		t.Fatal("a detail is taken on the way through its parts")
	}
	goes(hs.c.page.more)
	hs.lists("Ana Silva", "Benjamin Okafor", "Cleo Marsh")
}

// The keyboard stays in a card that is built anew, also when that happens twice
// before it is laid out, and is not taken from elsewhere.
func TestTheKeyboardStaysWithThePerson(t *testing.T) {
	for name, tt := range map[string]struct {
		at    func(hs *harness) widget.Widget
		stays func(hs *harness, at widget.Widget) bool
	}{
		"at the address": {
			func(hs *harness) widget.Widget { return widget.FirstFocusable(hs.shown(emailKind)) },
			func(hs *harness, at widget.Widget) bool { return at == widget.FirstFocusable(hs.shown(emailKind)) },
		},
		"outside the card": {
			func(hs *harness) widget.Widget { return hs.c.page.more },
			func(hs *harness, at widget.Widget) bool { return at == hs.c.page.more },
		},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, few, setup{})
			hs.follows()
			hs.opens("Ben Okafor")
			hs.Do(func() {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowWidth, H: windowHeight})
				if err := hs.router.SetFocus(tt.at(hs)); err != nil {
					t.Fatal(err)
				}
			})
			for range 2 {
				hs.contacts.elsewhere("Ben Okafor", func(c *contactsapi.Contact) { c.Note += "." })
				hs.Do(hs.c.Changed)
			}
			hs.Run(func() {
				if at := hs.router.Focused(); !tt.stays(hs, at) {
					t.Errorf("the keyboard went to %T", at)
				}
			})
		})
	}
}

// What one does with a person is offered as soon as they are opened, and only what
// they can be reached by.
func TestOpeningAPersonOffersWhatOneDoesWithThem(t *testing.T) {
	hs := newHarness(t, few, setup{})
	for name, want := range map[string][]bool{"Ben Okafor": {true, false}, "Cleo Marsh": {false, true}} {
		hs.opens(name)
		says := hs.reads()
		for i, button := range []string{"Write", "Call"} {
			if slices.Contains(says, button) != want[i] {
				t.Errorf("%s has %q, and %q offered: %v", name, says, button, !want[i])
			}
		}
	}
}

// A card comes from others: what it says is an address opens only where that is to
// the web, a calendar or a phone, and reads as text where it is not.
func TestACardOpensNoAddressOfAnyOtherKind(t *testing.T) {
	opens := map[string]string{
		"URL:https://example.org/a":            "https://example.org/a",
		"URL:HTTPS://example.org/a":            "HTTPS://example.org/a",
		"URL:example.org/a":                    "https://example.org/a",
		"URL:webcal://example.org/moon.ics":    "webcal://example.org/moon.ics",
		"TEL:+44 (20) 7946-0958":               "tel:+442079460958",
		"URL:file:///home/ana/.ssh/id_ed25519": "",
		"URL:FILE:///etc/passwd":               "",
		"URL:javascript:alert(1)":              "",
		"URL:data:text/html,hello":             "",
		"URL:smb://host/share":                 "",
		"URL:steam://run/1":                    "",
		"URL://host/share":                     "",
		"TEL:file:///etc/passwd":               "",
		"IMPP:file:///etc/passwd":              "",
		"X-JABBER:javascript:alert(1)":         "",
	}
	written := slices.Sorted(maps.Keys(opens))
	name := func(i int) string { return fmt.Sprintf("Eve %d", i) }
	hs := newHarness(t, func(s *served) {
		cards := make([]string, len(written))
		for i, line := range written {
			cards[i] = lines(fmt.Sprintf("UID:eve-%d", i), "FN:"+name(i), line)
		}
		s.holds(contactstest.Name, cards...)
	}, setup{})
	for i, line := range written {
		t.Run(line, func(t *testing.T) {
			want := opens[line]
			hs.Opened = nil
			hs.opens(name(i))
			var do []*widget.Button
			hs.Run(func() {
				for _, b := range treetest.All[*widget.Button](hs.c.page.body) {
					if name := plain(widget.Describe(b).Name); strings.HasPrefix(name, "Open") || strings.HasPrefix(name, "Call") {
						do = append(do, b)
					}
				}
			})
			_, said, _ := strings.Cut(line, ":")
			if text := strings.Join(hs.reads(), " "); !strings.Contains(text, said[strings.LastIndexByte(said, '/')+1:]) {
				t.Errorf("the card does not say %q but %q", said, text)
			}
			if (len(do) > 0) != (want != "") {
				t.Fatalf("there are %d buttons that open it", len(do))
			}
			hs.key('l', app.ModCtrl)
			for _, b := range do {
				hs.Do(b.OnClick)
			}
			for _, opened := range hs.Opened {
				if opened != want {
					t.Errorf("it opened %q, want %q", opened, want)
				}
			}
			if want != "" && len(hs.Opened) == 0 {
				t.Error("nothing was opened")
			}
		})
	}
}

// The button that hides the list says so, and by which key.
func TestTheButtonOfTheListSaysWhatItDoes(t *testing.T) {
	hs := newHarness(t, few, setup{})
	for _, says := range []string{"Hide the List", "Show the List"} {
		hs.Run(func() {
			if tip := hs.c.page.alone.TooltipText(); tip != keymap.Tip(says, aloneKeys) {
				t.Errorf("the button of the list says %q, want %q", tip, keymap.Tip(says, aloneKeys))
			}
		})
		hs.Do(func() { hs.c.panes.ToggleList(nil) })
	}
}

// Nora is listed by her name, not by her title.
func TestATitledPersonIsUnderTheLetterOfTheirName(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		few(s)
		s.holds(contactstest.Name, lines("UID:nora", "FN:Dr. Nora Castellanos", "N:Castellanos;Nora;;Dr.;"))
	}, setup{})
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh", nora)
	hs.Run(func() {
		if all := hs.c.list.rows.All(); all[len(all)-1].section != "N" {
			t.Errorf("Nora is under %q", all[len(all)-1].section)
		}
	})
}

// Who is opened from elsewhere is in view in the list too.
func TestWhoIsOpenedIsInViewInTheList(t *testing.T) {
	hs := newHarness(t, village(t, photo), setup{})
	for _, name := range []string{nora, "Adam Brook"} {
		hs.opens(name)
		hs.lay(windowWidth, windowHeight)
		hs.Run(func() {
			at := slices.IndexFunc(hs.c.list.rows.All(), func(e entry) bool { return e.title == name })
			if b, shown := hs.c.list.list.ItemBounds(at); !shown || b.Y < hs.c.list.list.Bounds().Y {
				t.Errorf("the row of %s lies at %+v, shown %t", name, b, shown)
			}
		})
	}
}

func TestLettersJump(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		few(s)
		s.holds(contactstest.Name, lines("UID:zoe", "FN:Zoë Quist", "N:Quist;Zoë;;;"))
	}, setup{})
	hs.Do(func() { hs.c.list.letters.jump("Z") })
	hs.says("Zoë Quist")
	hs.Do(func() { hs.c.focus(hs.c.list.list) })
	hs.key(xkb.KeyUp, app.ModAlt)
	hs.says("Cleo Marsh")
	hs.key(xkb.KeyDown, app.ModAlt)
	hs.says("Zoë Quist")
}

func TestADeletedPersonGivesWayToTheNextAndComesBack(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.key(xkb.KeyDelete, 0)
	hs.lists("Ben Okafor", "Cleo Marsh")
	hs.says("Ben Okafor")
	hs.said("Contact deleted")
	hs.undoes()
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	if n := len(hs.contacts.who("Ana Silva").Cards); n != 2 {
		t.Errorf("Ana came back with %d cards", n)
	}
}

func TestAPersonWhoCannotBeDeletedStays(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.contacts.refused = contactsapi.ErrReadOnly
	hs.key(xkb.KeyDelete, 0)
	hs.said("This address book cannot be changed")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	hs.says("Ana Silva")
}

// twins are two who may be the same and are not joined by themselves.
func twins(s *served) {
	s.adds("Work")
	s.holds(contactstest.Name, lines("UID:1", "FN:Finn Berg", "N:Berg;Finn;;;", "EMAIL:finn@example.org"))
	s.holds("Work", lines("UID:2", "FN:Finn Berg", "N:Berg;Finn;;;", "TEL:+47 22 85 50 50"))
}

func TestWhoMayBeTheSameIsOfferedAndNeverJoinedUnasked(t *testing.T) {
	hs := newHarness(t, twins, setup{})
	hs.lists("Finn Berg", "Finn Berg")
	hs.says("Finn Berg may be the same person")
	hs.press(hs.c.page.body, "Compare")
	hs.says("Is this the same person?")
	hs.says("finn@example.org")
	hs.says("+47 22 85 50 50")
	hs.lists("Finn Berg", "Finn Berg")
	hs.press(hs.c.page.body, "Join")
	hs.lists("Finn Berg")
	hs.says("finn@example.org")
	hs.says("Address Book: Work")
	hs.press(hs.c.page.body, "Address Book: Work")
	hs.surface.Choose("Separate from This Person")
	hs.lists("Finn Berg", "Finn Berg")
}

func TestAJoinIsUndone(t *testing.T) {
	hs := newHarness(t, twins, setup{})
	hs.Do(func() { hs.c.list.list.SelectRows(0, 1) })
	hs.says("2 people")
	hs.key('j', app.ModCtrl)
	hs.lists("Finn Berg")
	hs.undoes()
	hs.lists("Finn Berg", "Finn Berg")
}

func TestTwoWhoAreKeptApartAreNotOfferedAgain(t *testing.T) {
	hs := newHarness(t, twins, setup{})
	hs.Do(func() { hs.c.show(Place{Kind: PlaceDuplicates}) })
	hs.lists("Finn Berg")
	hs.press(hs.c.page.body, "Keep Apart")
	hs.lists("Finn Berg", "Finn Berg")
	if got := hs.reads(); slices.Contains(got, "Finn Berg may be the same person") {
		t.Errorf("they are offered again: %q", got)
	}
}

func TestTheLinkOfAPersonLeadsBackToThem(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.Do(hs.c.copyLink)
	copied, err := hs.copied.Bytes(mediatype.UTF8Text)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := startOf([]string{string(copied)}).Person, hs.contacts.who("Ben Okafor").ID; got != want {
		t.Errorf("%s starts with %q, want %q", copied, got, want)
	}
	if got := (Start{Person: hs.contacts.who("Ben Okafor").ID}).args(); len(got) != 1 || got[0] != string(copied) {
		t.Errorf("a window that runs is given %q, want %s", got, copied)
	}
}

func TestAGroupIsMadeFilledRenamedAndDeleted(t *testing.T) {
	hs := newHarness(t, few, setup{})
	named := func(name string) {
		t.Helper()
		hs.Do(func() {
			e := treetest.First[*widget.Entry](t, hs.Popovers[len(hs.Popovers)-1].Content)
			e.SetText(name)
			e.OnActivate(name)
		})
	}
	hs.Do(hs.c.newGroup)
	hs.surface.Choose(contactstest.Name)
	named("Crew")
	hs.lists()
	hs.Do(func() { hs.c.show(Place{}) })
	hs.opens("Ben Okafor")
	hs.key('g', app.ModCtrl)
	hs.surface.Choose("Crew")
	hs.said("Added to “Crew”")
	hs.Do(func() { hs.c.show(groupPlace(hs.c.shelves.groups[0].ID)) })
	hs.lists("Ben Okafor")
	hs.Do(hs.c.renameGroup)
	named("Boat")
	if got := hs.c.title(hs.c.place()); got != "Boat" {
		t.Errorf("the group listed is %q", got)
	}
	hs.key('g', app.ModCtrl)
	hs.surface.Choose("Boat")
	hs.lists()
	hs.undoes()
	hs.lists("Ben Okafor")
	hs.Do(hs.c.deleteGroup)
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	hs.undoes()
	if len(hs.c.shelves.groups) != 1 {
		t.Error("the group did not come back")
	}
}

func TestPeopleAreDraggedOntoAGroupAndToOtherPrograms(t *testing.T) {
	hs := newHarness(t, few, setup{})
	made, err := hs.contacts.AddGroup(t.Context(), hs.contacts.book(contactstest.Name), "Crew", nil)
	if err != nil {
		t.Fatal(err)
	}
	hs.Do(hs.c.Changed)
	var drag *widget.DragContent
	var ben contactsapi.Summary
	hs.Run(func() {
		drag = hs.c.list.drag([]int{1})
		if e, any := hs.c.list.rows.At(1); any {
			ben = e.who[0]
		}
	})
	if len(hs.c.dragged) != 1 {
		t.Fatalf("%q are dragged", hs.c.dragged)
	}
	if p := groupPlace(made.ID); hs.c.side.takes(p, drag.Mimes) == "" || hs.c.side.takes(Place{}, drag.Mimes) != "" {
		t.Error("people go to groups and nowhere else")
	}
	hs.Do(func() {
		hs.c.side.drop(groupPlace(made.ID), "", nil)
		drag.OnDone(transfer.ActionCopy)
	})
	if g := hs.c.shelves.groups[0]; g.People != 1 {
		t.Errorf("the group has %d people", g.People)
	}
	for mime, want := range map[string]string{mediatype.Text: "Ben Okafor <ben@example.org>", mediatype.VCard: "FN:Ben Okafor", mediatype.URIList: "file:///run/Ben%20Okafor.vcf"} {
		data, err := drag.Bytes(mime)
		if err != nil || !strings.Contains(string(data), want) {
			t.Errorf("as %s it is %q, %v", mime, data, err)
		}
	}
	titled, err := drag.Bytes(mediatype.TitledLink)
	if want := []transfer.Link{{Title: "Ben Okafor", Address: addressOf(ben.ID).String()}}; err != nil || !slices.Equal(transfer.ParseLinks(titled), want) {
		t.Errorf("as links it is %q, %v, want %q", transfer.ParseLinks(titled), err, want)
	}
	if !bytes.Contains(hs.disk["/run/Ben Okafor.vcf"], []byte("ben@example.org")) {
		t.Error("the file that was dragged has nobody in it")
	}
}

func TestContactsOfAFileAreShownBeforeTheyAreAdded(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.disk["/new.vcf"] = []byte(lines("FN:Dee Holt", "EMAIL:dee@example.org") + lines("FN:Eli Vance"))
	hs.Do(func() { hs.c.ReadFiles([]string{"/new.vcf"}) })
	hs.says("Add these 2 contacts?")
	hs.says("dee@example.org")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	hs.press(hs.c.page.body, "Add")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh", "Dee Holt", "Eli Vance")
	hs.undoes()
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
}

func TestAFileIsDroppedOnTheListAndNobodyWhoIsThere(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.disk["/new.vcf"] = []byte(lines("FN:Dee Holt"))
	takes := func(want string) {
		t.Helper()
		hs.Do(func() {
			if mime := hs.c.list.pane.DragEnter([]string{mediatype.URIList}, widget.Point{}); mime != want {
				t.Errorf("the list takes %q, want %q", mime, want)
			}
		})
	}
	takes(mediatype.URIList)
	hs.Do(func() { hs.c.list.pane.Drop(mediatype.URIList, []byte("file:///new.vcf\r\n"), widget.Point{}) })
	hs.says("Dee Holt")
	hs.Do(func() { hs.c.list.drag([]int{1}) })
	takes("")
}

func TestAFileWithoutContactsIsRefused(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.disk["/note.txt"] = []byte("milk")
	hs.disk["/face.png"] = photo(t, 60, 60, color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	for path, want := range map[string]string{"/note.txt": "There is no contact in it", "/face.png": "There is no contact in it", "/gone.vcf": "Could not read the file"} {
		hs.Do(func() { hs.c.ReadFiles([]string{path}) })
		hs.said(want)
	}
	hs.says("Ana Silva")
}

// The code of a person is a contact again for who reads it.
func TestACodeIsSharedAndRead(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ana Silva")
	hs.Do(hs.c.shareCode)
	shown := treetest.First[*widget.Image](t, hs.Asked().Content)
	if plain(shown.AccessibleName()) != "QR code of Ana Silva" {
		t.Errorf("the code is called %q", shown.AccessibleName())
	}
	file, err := hs.contacts.Export(t.Context(), []contactsapi.CardID{hs.contacts.who("Ana Silva").ID})
	if err != nil {
		t.Fatal(err)
	}
	text, err := briefly(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "X-SHOE-SIZE") || strings.Contains(text, "Porto") || strings.Count(text, "ana@example.org") != 1 || !strings.Contains(text, "ORG:Harbour Office") {
		t.Errorf("the code says\n%s", text)
	}
	code, err := qrcode.Encode(text, codeResolution)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, code); err != nil {
		t.Fatal(err)
	}
	hs.disk["/code.png"] = b.Bytes()
	hs.Do(func() { hs.c.ReadFiles([]string{"/code.png"}) })
	hs.says("Add this contact?")
	hs.says("ana@work.example")
}

func TestPeopleAreExported(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.key('s', app.ModCtrl)
	if got := hs.disk["/home/Ben Okafor.vcf"]; !bytes.Contains(got, []byte("ben@example.org")) || bytes.Contains(got, []byte("Cleo")) {
		t.Errorf("the file of Ben has %q", got)
	}
	hs.Do(func() { hs.c.show(bookPlace(hs.contacts.book("Work"))) })
	hs.Do(hs.c.exportPlace)
	if got := hs.disk["/home/Work.vcf"]; !bytes.Contains(got, []byte("ana@work.example")) || bytes.Contains(got, []byte("Ben")) {
		t.Errorf("the file of the book has %q", got)
	}
}

func TestAPictureIsChosenDroppedPastedAndTakenAway(t *testing.T) {
	face := photo(t, 1200, 900, color.NRGBA{0x40, 0x80, 0xc0, 0xff}, color.NRGBA{0xf0, 0xd0, 0x60, 0xff})
	give := map[string]func(hs *harness){
		"chosen": func(hs *harness) {
			hs.chosen = "/face.png"
			hs.key('p', app.ModCtrl|app.ModShift)
		},
		"dropped": func(hs *harness) {
			hs.Do(func() {
				p := hs.c.page.card().portrait
				if mime := p.DragEnter([]string{mediatype.Text, mediatype.URIList}, widget.Point{}); mime != mediatype.URIList {
					t.Fatalf("the portrait takes %q", mime)
				}
				p.Drop(mediatype.URIList, []byte("file:///face.png\r\n"), widget.Point{})
			})
		},
		"pasted": func(hs *harness) {
			hs.Do(func() { hs.c.page.card().portrait.PasteContent(mediatype.PNG, face) })
		},
	}
	for name, do := range give {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, few, setup{})
			hs.disk["/face.png"] = face
			hs.opens("Ben Okafor")
			do(hs)
			hs.said("Picture changed")
			ben := hs.contacts.who("Ben Okafor")
			file, err := hs.contacts.Export(t.Context(), []contactsapi.CardID{ben.ID})
			if err != nil {
				t.Fatal(err)
			}
			cards, err := vcard.Read(file)
			if err != nil {
				t.Fatal(err)
			}
			data, err := cards[0].Photo.Data()
			if err != nil {
				t.Fatal(err)
			}
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if side := img.Bounds().Size(); side.X != 512 || side.Y != 384 {
				t.Errorf("the picture kept is %v", side)
			}
			hs.Do(func() { hs.c.choosePicture(nil) })
			hs.surface.Choose("Remove Picture")
			if ben = hs.contacts.who("Ben Okafor"); ben.Picture != "" {
				t.Error("the picture stayed")
			}
			hs.undoes()
			if ben = hs.contacts.who("Ben Okafor"); ben.Picture == "" {
				t.Error("the picture did not come back")
			}
		})
	}
}

// A picture is of whom it was chosen for, whoever is open once it is.
func TestAPictureStaysWithWhomItWasChosenFor(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.disk["/face.png"] = photo(t, 60, 60, color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	hs.chosen, hs.asking = "/face.png", true
	hs.opens("Ben Okafor")
	hs.Do(func() { hs.c.choosePicture(nil) })
	hs.opens("Cleo Marsh")
	hs.Do(hs.answer)
	if ben, cleo := hs.contacts.who("Ben Okafor").Picture, hs.contacts.who("Cleo Marsh").Picture; ben == "" || cleo != "" {
		t.Errorf("Ben has the picture %q and Cleo %q", ben, cleo)
	}
}

func TestWhatIsNoPictureIsRefused(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.Do(func() { hs.c.page.card().setPicture([]byte("milk")) })
	hs.said("Could not use the picture")
	if hs.contacts.who("Ben Okafor").Picture != "" {
		t.Error("it is a picture now")
	}
}

func TestOneWritesCallsAndInvites(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ana Silva")
	hs.key('m', app.ModCtrl)
	hs.key('m', app.ModCtrl|app.ModShift)
	hs.key('l', app.ModCtrl)
	if len(hs.around.composed) != 1 || !slices.Equal(hs.around.composed[0].To, []string{"Ana Silva <ana@example.org>"}) {
		t.Errorf("the mails begun are %+v", hs.around.composed)
	}
	if len(hs.around.invited) != 1 || !slices.Equal(hs.around.invited[0].People, []calendarapi.Person{{Name: "Ana Silva", Address: "ana@example.org"}}) {
		t.Errorf("the events begun are %+v", hs.around.invited)
	}
	if !slices.Equal(hs.Opened, []string{"tel:+351912345678"}) {
		t.Errorf("opened %q", hs.Opened)
	}
	hs.Do(func() { hs.c.list.list.SelectRows(0, 1, 2) })
	hs.key('m', app.ModCtrl)
	if got := hs.around.composed[1].To; !slices.Equal(got, []string{"Ana Silva <ana@example.org>", "Ben Okafor <ben@example.org>"}) {
		t.Errorf("the mail to three is to %q", got)
	}
}

func TestWhatDoesNotApplyIsNotDone(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Cleo Marsh")
	hs.key('m', app.ModCtrl)
	hs.key('j', app.ModCtrl)
	hs.key('l', app.ModCtrl|app.ModShift)
	if len(hs.around.composed) != 0 || len(hs.Opened) != 0 {
		t.Errorf("composed %v and opened %q", hs.around.composed, hs.Opened)
	}
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
}

// busy is what the other programs have of Ana.
func busy() *others {
	at := now.Unix()
	return &others{
		mail: []mailapi.Summary{
			{ID: 7, Date: at - 7200, FromAddr: "ana@example.org", Subject: "The boat is ready"},
			{ID: 8, Date: at - 200000, FromAddr: "ana@example.org", Subject: "Charts", Attachments: true},
		},
		bodies: map[int64]mailapi.Body{8: {Attachments: []mailapi.Attachment{{Name: "harbour.pdf"}, {Name: "logo.png", ContentID: "logo"}}}},
		events: []calendarapi.Occurrence{
			{Key: calendarapi.Key{Entry: 1}, Summary: "Sail to the lighthouse", Start: calendarapi.At(now.AddDate(0, 0, 2)), End: calendarapi.At(now.AddDate(0, 0, 2))},
			{Key: calendarapi.Key{Entry: 2}, Summary: "Long over", Start: calendarapi.At(now.AddDate(0, 0, -2)), End: calendarapi.At(now.AddDate(0, 0, -2))},
		},
		notes: []notesapi.Entry{{ID: "crew.md", Title: "Crew of the summer", Modified: now.AddDate(0, 0, -5).UnixNano()}},
	}
}

func TestTheCardShowsWhatOtherProgramsHaveOfThem(t *testing.T) {
	hs := newHarness(t, few, setup{around: busy()})
	hs.opens("Ana Silva")
	for _, want := range []string{"Recent Mail", "The boat is ready", "Coming Events", "Sail to the lighthouse", "Notes That Name Them", "Crew of the summer", "Files They Sent", "harbour.pdf"} {
		hs.says(want)
	}
	if got := hs.reads(); slices.Contains(got, "Long over") || slices.Contains(got, "logo.png") {
		t.Errorf("the card says %q", got)
	}
	hs.Do(func() {
		for _, b := range treetest.All[*widget.Button](hs.c.page.card().more.Box) {
			b.OnClick()
		}
	})
	if len(hs.around.opened) != 5 {
		t.Errorf("opened %v", hs.around.opened)
	}
}

func TestProgramsThatDoNotAnswerAreLeftOut(t *testing.T) {
	around := busy()
	around.absent = errors.New("the service does not run")
	hs := newHarness(t, few, setup{around: around})
	hs.opens("Ana Silva")
	hs.says("ana@example.org")
	if got := hs.reads(); slices.Contains(got, "Recent Mail") || slices.Contains(got, "Coming Events") {
		t.Errorf("the card says %q", got)
	}
	hs.key('m', app.ModCtrl)
	hs.said("The other app does not answer")
}

func TestBirthdaysComeInTheirOrder(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		s.holds(contactstest.Name, lines("UID:1", "FN:Past", "BDAY:1990-12-14"))
		s.holds(contactstest.Name, lines("UID:2", "FN:Soon", "BDAY:1980-12-16"))
		s.holds(contactstest.Name, lines("UID:3", "FN:Next year", "BDAY:--0102"))
		s.holds(contactstest.Name, lines("UID:4", "FN:Never"))
	}, setup{memory: Remembered{Place: Place{Kind: PlaceDays}}})
	hs.lists("Soon", "Next year", "Past")
	if got := hs.c.list.rows.All()[0].detail; plain(got) != "tomorrow · turns 46" {
		t.Errorf("the first is %q", got)
	}
}

func TestACardMovesToAnotherBookAndBack(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.opens("Ben Okafor")
	hs.press(hs.c.page.body, "Address Book: Home")
	hs.surface.Choose("Move to Address Book “\u2068Work\u2069”")
	hs.says("Address Book: Work")
	hs.said("Moved to address book “Work”")
	hs.undoes()
	hs.says("Address Book: Home")
}

func TestAnEmptyBookSaysWhatToDo(t *testing.T) {
	hs := newHarness(t, func(*served) {}, setup{})
	if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, "No contacts yet") || !slices.Contains(got, "New Contact") || !slices.Contains(got, "Import…") {
		t.Errorf("an empty list says %q", got)
	}
	hs.press(hs.c.list.empty, "New Contact")
	if _, ok := hs.c.page.view.(*form); !ok {
		t.Error("no contact was begun")
	}
}

func TestPeopleThatCannotBeReadAreTriedAgain(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.contacts.unread = errors.New("the service is gone")
	hs.Do(func() { hs.c.show(Place{}) })
	if got := treetest.Labels(hs.c.list.empty); !slices.Contains(got, "Could not read the contacts") {
		t.Errorf("the list says %q", got)
	}
	hs.contacts.unread = nil
	hs.press(hs.c.list.empty, "Update Now")
	hs.lists("Ana Silva", "Ben Okafor", "Cleo Marsh")
	if hs.contacts.synced != 1 {
		t.Errorf("synced %d times", hs.contacts.synced)
	}
}

// Every action of the window has a name and no two buttons that show the same
// icon do different things.
func TestNoTwoActionsShareAnIcon(t *testing.T) {
	seen := map[string]string{}
	for _, s := range newActions().keys {
		for _, a := range s.Actions {
			if a.Icon == "" {
				continue
			}
			if other, taken := seen[a.Icon]; taken && other != a.Name {
				t.Errorf("%s and %s both show %s", other, a.Name, a.Icon)
			}
			seen[a.Icon] = a.Name
		}
	}
}

func TestSettingsAndAccountsOpenTheirPages(t *testing.T) {
	hs := newHarness(t, few, setup{})
	hs.key(',', app.ModCtrl)
	hs.c.actions.accounts.Run(hs.c, nil)
	if want := []settingspage.Setting{{Path: settingspage.ContactsPath}, {Path: settingspage.AccountsPath}}; !reflect.DeepEqual(hs.settings, want) {
		t.Errorf("it opened %+v, want %+v", hs.settings, want)
	}
}

// crowd are more people than the list shows at once, each other one of a mill,
// and two in a book of their own.
func crowd(s *served) {
	s.adds("Work")
	cards := make([]string, 60)
	for i := range cards {
		cards[i] = lines(fmt.Sprintf("UID:u%d", i), fmt.Sprintf("FN:Person %02d", i), fmt.Sprintf("N:%02d;Person;;;", i), "ORG:Harbour "+[]string{"Mill", "Office"}[i%2])
	}
	s.holds(contactstest.Name, cards...)
	s.holds("Work", lines("UID:zoe", "FN:Zoe Wren", "N:Wren;Zoe;;;"), lines("UID:zed", "FN:Zed Wren", "N:Wren;Zed;;;"))
}

// inView are the rows of the list on screen, by what they are of.
func (hs *harness) inView() map[string]widget.Widget {
	hs.lay(windowWidth, windowHeight)
	out := map[string]widget.Widget{}
	hs.Run(func() {
		widget.CollectDamage(hs.c.Root())
		for _, w := range hs.c.list.list.Children() {
			at, _ := w.(widget.AccessibleItem).AccessibleItem()
			out[hs.c.list.rows.All()[at-1].key] = w
		}
	})
	return out
}

// redraws reports whether anything of the list is drawn after do.
func (hs *harness) redraws(do func()) (drawn bool) {
	hs.inView()
	hs.Do(do)
	hs.lay(windowWidth, windowHeight)
	hs.Run(func() {
		rects, _ := widget.CollectDamage(hs.c.Root())
		drawn = slices.ContainsFunc(rects, func(r render.Rect) bool { return !r.Intersect(hs.c.list.list.Bounds()).Empty() })
	})
	return drawn
}

func (hs *harness) offset() (y int) {
	hs.Run(func() { y = hs.c.list.list.AxisRange(widget.Column).Offset })
	return y
}

func TestASearchDrawsOnlyWhatItChanges(t *testing.T) {
	hs := newHarness(t, crowd, setup{})
	hs.Do(func() { hs.c.list.find("harb") })
	was := hs.inView()
	if len(was) == 0 {
		t.Fatal("nothing is found")
	}
	if hs.redraws(func() { hs.c.list.find("harbour") }) {
		t.Error("a search that finds the same draws the list again")
	}
	if now := hs.inView(); !maps.Equal(now, was) {
		t.Error("a search that finds the same makes rows again")
	}
	for _, words := range []string{"harbour mill", "harbour"} {
		was := hs.inView()
		hs.Do(func() { hs.c.list.find(words) })
		now, stay := hs.inView(), 0
		for id, w := range now {
			if before, stood := was[id]; stood {
				stay++
				if before != w {
					t.Errorf("the search for %q makes the row of %v again", words, id)
				}
			}
		}
		if stay == 0 || len(now) == stay && len(now) == len(was) {
			t.Errorf("the search for %q has %d rows in view, %d of them from before", words, len(now), stay)
		}
	}
}

func TestAnotherPlaceStartsAtItsTop(t *testing.T) {
	hs := newHarness(t, crowd, setup{})
	hs.inView()
	hs.Do(func() {
		hs.c.list.list.Select(50)
		hs.c.list.list.Reveal(50)
	})
	hs.inView()
	if hs.offset() == 0 {
		t.Fatal("the list is not scrolled")
	}
	hs.Do(func() { hs.c.show(bookPlace(hs.contacts.book("Work"))) })
	hs.inView()
	hs.Run(func() {
		if got := hs.c.list.list.Selection(); !slices.Equal(got, []int{0}) {
			t.Errorf("%v are selected, want the first", got)
		}
	})
	if y := hs.offset(); y != 0 || len(hs.listed()) != 2 {
		t.Errorf("the list is at %d of %q", y, hs.listed())
	}
}

func TestTheListShowsTheLastAnswerUntilTheNext(t *testing.T) {
	hs := newHarness(t, crowd, setup{})
	was, focused := hs.listed(), hs.Focused
	asks := func(words string, waits func()) {
		t.Helper()
		hs.Do(func() {
			hs.c.list.find(words)
			waits()
		})
	}
	asks("zebra", func() {
		if got := len(hs.c.list.rows.All()); got != len(was) || hs.c.list.empty.Visible() {
			t.Errorf("before the answer the list has %d rows of %d", got, len(was))
		}
		for _, key := range []widget.KeyAction{widget.KeyDown, widget.KeyEnter} {
			field := &searchField{l: hs.c.list}
			if !field.InterceptKey(hs.c.list.search, key, 0) || hs.Focused != focused {
				t.Error("a key goes to a row that is not an answer")
			}
		}
	})
	says := func() (out []string) {
		hs.Run(func() { out = treetest.Labels(hs.c.list.empty) })
		return out
	}
	if got := says(); len(hs.listed()) != 0 || !slices.Contains(got, locale.T().Get("contacts-nobody-found")) {
		t.Errorf("nothing is found and it says %q", got)
	}
	var page widget.Widget
	hs.Run(func() { page = hs.c.list.empty.Children()[0] })
	hs.searches("zebras")
	hs.Run(func() {
		if hs.c.list.empty.Children()[0] != page {
			t.Error("nothing is found again and it is said anew")
		}
	})
	hs.searches("")
	hs.contacts.unread = errors.New("away")
	hs.searches("harbour")
	if got := says(); len(hs.listed()) != 0 || !slices.Contains(got, locale.T().Get("contacts-read-failed")) {
		t.Errorf("a search that fails leaves %q and says %q", hs.listed(), got)
	}
	hs.contacts.unread = nil
	hs.Do(hs.c.Changed)
	if len(hs.listed()) == 0 {
		t.Error("the search is not made again")
	}
}
