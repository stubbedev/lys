package client

import (
	"encoding/base64"
	"fmt"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

type look struct {
	name  string
	style func(*config.StylingConfig)
}

var looks = laidOut([]look{
	{"dark", func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark }},
	{"light", func(s *config.StylingConfig) {
		s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	}},
})

// laidOut are the looks to lay a window out in: they differ in what is drawn
// alone, which under the race detector is nothing.
func laidOut(all []look) []look {
	if testbuild.Race {
		return all[:1]
	}
	return all
}

// goldens are the shots that are held to what they were.
var goldens = windowtest.Goldens{
	"window-dark-1120": true, "window-light-1120": true, "window-light-720": true, "sidebar-dark-720": true,
	"list-light-420": true, "card-dark-420": true, "window-light-2240": true,
	"empty-light": true, "pair-dark-1120": true, "several-light-1120": true, "days-light-1120": true,
	"editing-dark-100": true, "editing-light-125": true, "editing-dark-200": true, "conflict-light-100": true,
	"form-light-100": true, "form-dark-125": true, "menu-light-100": true, "code-dark-100": true,
}

// village is an address book of someone who knows some people.
func village(t *testing.T) func(*served) {
	faces := []struct{ over, under color.NRGBA }{
		{color.NRGBA{0x7a, 0xa8, 0xc4, 0xff}, color.NRGBA{0xe8, 0xc3, 0x9e, 0xff}},
		{color.NRGBA{0xb5, 0xc9, 0x8a, 0xff}, color.NRGBA{0x8a, 0x5a, 0x44, 0xff}},
	}
	pictured := func(i int) string {
		return "PHOTO;ENCODING=b;TYPE=PNG:" + base64.StdEncoding.EncodeToString(photo(t, 400, 400, faces[i].over, faces[i].under))
	}
	return func(s *served) {
		few(s)
		home := []string{
			lines("UID:adam", "FN:Adam Brook", "N:Brook;Adam;;;", "EMAIL:adam@example.org", "BDAY:1988-12-16", pictured(0)),
			lines("UID:bea", "FN:Beatriz Almeida de Vasconcelos", "N:Almeida de Vasconcelos;Beatriz;;;", "ORG:Institute for the History of Navigation", "EMAIL:beatriz.almeida.de.vasconcelos@institute.example", "BDAY:1979-02-03", pictured(1)),
			lines("UID:full", "FN:Dr. Nora Castellanos", "N:Castellanos;Nora;;Dr.;", "ORG:Lighthouse Trust", "TITLE:Head of Restoration",
				"EMAIL;TYPE=WORK:nora@lighthouse.example", "EMAIL;TYPE=HOME:nora@example.org", "TEL;TYPE=CELL:+351 912 000 111", "TEL;TYPE=WORK:+351 213 000 222",
				"ADR;TYPE=HOME:;;Rua do Farol 12;Cascais;;2750-642;Portugal", "URL:https://meet.google.com/abc-defg-hij", "BDAY:1984-03-09", "NOTE:Prefers a call before noon. Knows everyone at the harbour.", pictured(0)),
		}
		for i, name := range []string{"Dina Roy", "Elif Aydın", "Finn Berg", "Greta Lund", "Hugo Marin", "Ines Pohl", "Jonas Weber", "Karin Holm", "Liam Doyle", "Mira Sen"} {
			home = append(home, lines(fmt.Sprintf("UID:%d", i), "FN:"+name, fmt.Sprintf("TEL:+45 20 30 40 %02d", i), fmt.Sprintf("BDAY:19%d-0%d-1%d", 70+i, 1+i%9, i%10)))
		}
		s.holds(contactstest.Name, home...)
		s.holds("Work", lines("UID:finn-work", "FN:Finn Berg", "N:Berg;Finn;;;", "EMAIL;TYPE=WORK:finn@shipyard.example", "ORG:Berg Shipyard", "TITLE:Owner"))
		for name, who := range map[string][]string{"Crew": {"Ben Okafor", "Greta Lund", "Mira Sen"}} {
			ids := make([]contactsapi.CardID, len(who))
			for i, w := range who {
				ids[i] = s.who(w).ID
			}
			if _, err := s.AddGroup(t.Context(), s.book(contactstest.Name), name, ids); err != nil {
				t.Fatal(err)
			}
		}
	}
}

const nora = "Dr. Nora Castellanos"

// noras are what the other programs have of Nora.
func noras() *others {
	o := busy()
	for i := range o.mail {
		o.mail[i].FromAddr = "nora@lighthouse.example"
	}
	o.events = append(o.events, calendarapi.Occurrence{Key: calendarapi.Key{Entry: 3}, Summary: "Inspection of the lamp room with the whole committee", Start: calendarapi.DayOf(now.AddDate(0, 0, 9)), End: calendarapi.DayOf(now.AddDate(0, 0, 10))})
	return o
}

func scaled(l look, scale config.ScaleFactor) func(*config.StylingConfig) {
	return func(s *config.StylingConfig) {
		l.style(s)
		s.Scale = scale
	}
}

// The window lays out at every width, in both schemes and at twice the scale;
// with LYS_TEST_SHOTS set each is saved to be looked at.
func TestTheWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		for _, size := range []struct {
			w, h  int
			scale config.ScaleFactor
		}{{windowWidth, windowHeight, 1}, {720, 700, 1}, {420, 700, 1}, {2 * windowWidth, 2 * windowHeight, 2}} {
			t.Run(fmt.Sprintf("%s-%d", l.name, size.w), func(t *testing.T) {
				hs := newHarness(t, village(t), setup{style: scaled(l, size.scale), around: noras()})
				win := hs.Frames(hs.c.Root(), size.w, size.h)
				win.SetMotion(anim.MotionNone)
				shot := func(name string) {
					t.Helper()
					win.Draw()
					win.Within(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, size.w))
				}
				if size.w == 420 {
					shot("list")
					hs.opens(nora)
					shot("card")
					return
				}
				hs.opens(nora)
				shot("window")
				if size.w == 720 {
					hs.Do(func() { hs.c.panes.ToggleSidebar(nil) })
					shot("sidebar")
					return
				}
				hs.Do(func() { hs.c.show(Place{Kind: PlaceDays}) })
				shot("days")
				hs.Do(func() { hs.c.show(Place{Kind: PlaceDuplicates}) })
				hs.Do(func() { hs.c.list.list.SelectRows(0) })
				shot("pair")
				hs.Do(func() { hs.c.show(Place{}) })
				hs.Do(func() { hs.c.list.list.SelectRows(1, 2, 3) })
				shot("several")
			})
		}
	}
}

func TestAnEmptyWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		hs := newHarness(t, func(*served) {}, setup{style: l.style})
		win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
		win.SetMotion(anim.MotionNone)
		win.Within("empty", hs.c.Root())
		win.Shot(goldens, "empty-"+l.name)
	}
}

// What one types in is whole and reads well with long words, at every scale.
func TestWhatOneTypesInLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	i18ntest.Speak(t, "de", i18ntest.Messages{T: &locale.T, Assets: locale.Assets()}, i18ntest.Messages{T: &shelllocale.Desktop, Assets: shelllocale.Assets()})
	for _, l := range looks {
		for _, scale := range []config.ScaleFactor{1, 1.25, 2} {
			t.Run(fmt.Sprintf("%s-%v", l.name, scale), func(t *testing.T) {
				hs := newHarness(t, village(t), setup{style: scaled(l, scale), around: noras()})
				win := hs.Frames(hs.c.Root(), hs.c.cfg.Px(windowWidth), hs.c.cfg.Px(windowHeight))
				win.SetMotion(anim.MotionNone)
				shot := func(name string) {
					t.Helper()
					win.Draw()
					win.Within(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, int(scale*100)))
				}
				hs.opens(nora)
				hs.Do(hs.field(nameKind).edit)
				hs.Do(hs.field(birthdayKind).edit)
				shot("editing")
				hs.opens("Ben Okafor")
				f := hs.types(emailKind, "ben@mine.example")
				hs.contacts.elsewhere("Ben Okafor", func(c *contactsapi.Contact) {
					c.Emails = []contactsapi.Field{{Value: "ben@theirs.example"}}
				})
				hs.Do(f.commit)
				shot("conflict")
				hs.Do(func() { hs.c.Begin(contactsapi.Mailbox{Name: "Dee Holt", Address: "dee@example.org"}) })
				shot("form")

				over := func(name string, content widget.Widget) {
					t.Helper()
					var w, h int
					under := widget.NewBox(widget.Column, 0, 0)
					hs.Run(func() {
						under.SetElement("window")
						under.AddClass("contacts-client")
						under.AttachStylesheet(hs.c.cfg.Sheet)
						under.Append(content, true)
						w = under.Measure(widget.Row, widget.Unknown).Nat
						h = under.Measure(widget.Column, w).Nat
					})
					win := hs.Frames(under, w, h)
					win.SetMotion(anim.MotionNone)
					win.Within(name, content)
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, int(scale*100)))
				}
				hs.opens(nora)
				hs.Do(hs.c.shareCode)
				over("code", hs.Asked().Content)
				hs.Do(func() { hs.c.page.more.OnClick() })
				var menu widget.Widget
				hs.Run(func() { menu = widget.NewMenu(hs.c.cfg.Face(styling.Body), hs.surface.Menu...) })
				over("menu", menu)
			})
		}
	}
}

// The letter that the list is at is told by its ink, with no box around it.
func TestTheLetterOfTheListIsMarkedByItsInk(t *testing.T) {
	sheet := apptheme.New(config.Defaults()).Sheet
	h := windowtest.New(t, sheet, func() {})
	rows := make([]entry, fewSections)
	for i := range rows {
		rows[i].section = string(rune('H' + i))
	}
	var l *letters
	var root *widget.Box
	h.Run(func() {
		l = newLetters(Config{Font: treetest.Font(t), Scale: 1}, func(string) {})
		l.become(rows)
		root = widget.NewBox(widget.Column, 0, 0)
		root.SetElement("window")
		root.AddClass("contacts-client")
		root.AttachStylesheet(sheet)
		root.Append(l.root, true)
	})
	win := h.Frames(root, 40, 200)
	win.SetMotion(anim.MotionNone)
	for marked, r := range rows {
		h.Do(func() { l.mark(r.section) })
		win.Draw()
		img := win.Pixels()
		ground := img.NRGBAAt(39, 199)
		contrast := func(at color.NRGBA) float64 {
			return material.ContrastRatio(material.RGB(at.R, at.G, at.B), material.RGB(ground.R, ground.G, ground.B))
		}
		inks := make([]color.NRGBA, len(rows))
		for i := range rows {
			var b render.Rect
			h.Run(func() { b = l.list.RowAt(i).Bounds() })
			if at := img.NRGBAAt(b.X+b.W/2, b.Y); at != ground {
				t.Errorf("letter %d has a box %v on %v", i, at, ground)
			}
			inks[i] = ground
			for y := b.Y; y < b.Y+b.H; y++ {
				for x := b.X; x < b.X+b.W; x++ {
					if at := img.NRGBAAt(x, y); contrast(at) > contrast(inks[i]) {
						inks[i] = at
					}
				}
			}
		}
		const least = 3
		quiet := inks[(marked+1)%len(inks)]
		for i, ink := range inks {
			if alike(ink, quiet) == (i == marked) || contrast(ink) < least {
				t.Errorf("at %s letter %d is %v, of contrast %.2f, beside %v", r.section, i, ink, contrast(ink), quiet)
			}
		}
	}
}

// alike are two inks that differ by no more than the edges of their letters.
func alike(a, b color.NRGBA) bool {
	const edge = 8
	near := func(x, y uint8) bool { return max(x, y)-min(x, y) <= edge }
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}

func TestEveryControlIsNamedForAScreenReader(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, village(t), setup{around: noras()})
	for _, w := range []int{windowWidth, 720, 420} {
		hs.lay(w, windowHeight)
		hs.opens(nora)
		hs.Named(fmt.Sprintf("the window at %d", w), hs.c.Root())
	}
	hs.Do(hs.field(birthdayKind).edit)
	hs.Named("a date that is typed", hs.c.page.root)
	hs.Do(func() { hs.c.Begin(contactsapi.Mailbox{}) })
	hs.Named("a new contact", hs.c.page.root)
	hs.Do(hs.c.newBook)
	hs.Named("the question for a book", hs.Asked().Content)
}
