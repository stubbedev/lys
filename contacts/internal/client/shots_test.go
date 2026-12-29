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
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

type look struct {
	name  string
	style func(*config.StylingConfig)
}

var looks = []look{
	{"dark", func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark }},
	{"light", func(s *config.StylingConfig) {
		s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	}},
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
		s.holds(contactstest.Name, lines("UID:adam", "FN:Adam Brook", "N:Brook;Adam;;;", "EMAIL:adam@example.org", "BDAY:1988-12-16", pictured(0)))
		s.holds(contactstest.Name, lines("UID:bea", "FN:Beatriz Almeida de Vasconcelos", "N:Almeida de Vasconcelos;Beatriz;;;", "ORG:Institute for the History of Navigation", "EMAIL:beatriz.almeida.de.vasconcelos@institute.example", "BDAY:1979-02-03", pictured(1)))
		for i, name := range []string{"Dina Roy", "Elif Aydın", "Finn Berg", "Greta Lund", "Hugo Marin", "Ines Pohl", "Jonas Weber", "Karin Holm", "Liam Doyle", "Mira Sen"} {
			s.holds(contactstest.Name, lines(fmt.Sprintf("UID:%d", i), "FN:"+name, fmt.Sprintf("TEL:+45 20 30 40 %02d", i), fmt.Sprintf("BDAY:19%d-0%d-1%d", 70+i, 1+i%9, i%10)))
		}
		s.holds("Work", lines("UID:finn-work", "FN:Finn Berg", "N:Berg;Finn;;;", "EMAIL;TYPE=WORK:finn@shipyard.example", "ORG:Berg Shipyard", "TITLE:Owner"))
		s.holds(contactstest.Name, lines("UID:full", "FN:Dr. Nora Castellanos", "N:Castellanos;Nora;;Dr.;", "ORG:Lighthouse Trust", "TITLE:Head of Restoration",
			"EMAIL;TYPE=WORK:nora@lighthouse.example", "EMAIL;TYPE=HOME:nora@example.org", "TEL;TYPE=CELL:+351 912 000 111", "TEL;TYPE=WORK:+351 213 000 222",
			"ADR;TYPE=HOME:;;Rua do Farol 12;Cascais;;2750-642;Portugal", "URL:https://meet.google.com/abc-defg-hij", "BDAY:1984-03-09", "NOTE:Prefers a call before noon. Knows everyone at the harbour.", pictured(0)))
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

// inGerman has the window speak German, whose words are long.
func inGerman(t *testing.T) {
	t.Helper()
	de, err := i18n.ParseLangID("de")
	if err != nil {
		t.Fatal(err)
	}
	german := func(assets i18n.Assets) func() *i18n.Loader {
		l, err := i18n.Select(assets, []i18n.LangID{de})
		if err != nil {
			t.Fatal(err)
		}
		return func() *i18n.Loader { return l }
	}
	own, shell := locale.T, shelllocale.Desktop
	t.Cleanup(func() { locale.T, shelllocale.Desktop = own, shell })
	locale.T, shelllocale.Desktop = german(locale.Assets()), german(shelllocale.Assets())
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
		win.Within("empty", hs.c.Root())
		win.Shot(goldens, "empty-"+l.name)
	}
}

// What one types in is whole and reads well with long words, at every scale.
func TestWhatOneTypesInLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	for _, l := range looks {
		for _, scale := range []config.ScaleFactor{1, 1.25, 2} {
			t.Run(fmt.Sprintf("%s-%v", l.name, scale), func(t *testing.T) {
				hs := newHarness(t, village(t), setup{style: scaled(l, scale), around: noras()})
				win := hs.Frames(hs.c.Root(), hs.c.cfg.Px(windowWidth), hs.c.cfg.Px(windowHeight))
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

// The letter that the list is at, and with it every chosen row, has an outline that
// is seen on every built-in theme, and the others have none.
func TestWhatIsChosenStandsOutInEveryTheme(t *testing.T) {
	const least = 3
	argb := func(c color.NRGBA) material.ARGB { return material.RGB(c.R, c.G, c.B) }
	for _, theme := range config.BuiltinThemes() {
		t.Run(theme.Name, func(t *testing.T) {
			conf := config.Defaults()
			conf.Styling.PaletteBaseTheme = theme.Name
			sheet := apptheme.New(conf).Sheet
			h := windowtest.New(t, sheet, func() {})
			var l *letters
			var root *widget.Box
			h.Run(func() {
				l = newLetters(Config{Font: treetest.Font(t), Scale: 1}, func(string) {})
				rows := make([]entry, fewSections)
				for i := range rows {
					rows[i].section = string(rune('A' + i))
				}
				l.become(rows)
				l.mark("B")
				root = widget.NewBox(widget.Column, 0, 0)
				root.SetElement("window")
				root.AddClass("contacts-client")
				root.AttachStylesheet(sheet)
				root.Append(l.root, true)
			})
			img := h.Frames(root, 40, 200).Pixels()
			edge := func(i int) (at, ground color.NRGBA) {
				var b render.Rect
				h.Run(func() { b = l.list.RowAt(i).Bounds() })
				return img.NRGBAAt(b.X+b.W/2, b.Y), img.NRGBAAt(39, 199)
			}
			if at, ground := edge(1); material.ContrastRatio(argb(at), argb(ground)) < least {
				t.Errorf("the outline %v of the chosen letter is %.2f from %v", at, material.ContrastRatio(argb(at), argb(ground)), ground)
			}
			if at, ground := edge(2); at != ground {
				t.Errorf("a letter that is not chosen has an outline %v on %v", at, ground)
			}
		})
	}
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
