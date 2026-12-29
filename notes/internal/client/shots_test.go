package client

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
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
	"window-dark-1120": true, "window-light-1120": true, "window-light-720": true, "list-dark-420": true, "note-light-420": true,
	"alone-light-1120": true, "wide-light-1120": true, "find-dark-1120": true, "folder-light-100": true,
	"slash-dark-100": true, "slash-light-125": true, "slash-dark-200": true,
	"bar-light-100": true, "bar-dark-125": true, "bar-light-200": true,
	"links-light-1120": true, "links-light-420": true, "notes-light-125": true, "notes-dark-200": true, "title-light-100": true,
	"versions-dark-1120": true, "versions-light-420": true,
	"handles-dark-1120": true, "kinds-dark-1120": true, "kinds-light-1120": true,
	"menu-light-100": true, "menu-dark-125": true, "menu-dark-200": true,
}

const trip = `# Walk along the coast

Bring the *good* boots and **two** maps, see [the route](route.md). #travel

![The bay in the morning](bay.png)

## Before we go

- [x] Book the ferry
- [ ] Ask Ana about the tent
- [ ] Charge the lamps

> The path is closed at high tide.

| Day | From | To |
| --- | --- | --- |
| Friday | Harbour | Lighthouse |
| Saturday | Lighthouse | Village |
`

// shelf are the notes of someone who has some.
func shelf(t *testing.T) func(*served) {
	return func(s *served) {
		if err := os.MkdirAll(filepath.Join(s.Dir, "travel"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.Dir, "travel", "bay.png"), photo(t, 600, 240), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, n := range []struct {
			id   notesapi.ID
			text string
			ago  time.Duration
		}{
			{"travel/coast.md", trip, 20 * time.Minute},
			{"work/plan.md", "# Plan for the next release\n\nWhat is left is the list of changes, the pictures in the documentation and a word with everyone who tested it. #work\n", 3 * time.Hour},
			{"work/2026/review.md", "# Review of the year\n\nThree things went well. #work\n", 27 * time.Hour},
			{"bread.md", "---\npinned: true\n---\n# Bread\n\nFlour, water, salt, and a day of patience. #kitchen\n", 75 * time.Hour},
			{"tea.md", "Tea to try again\n", 400 * time.Hour},
			{"recipes/soup.md", "# Soup\n\nLeeks and potatoes. #kitchen\n", 2000 * time.Hour},
		} {
			s.written(t, n.id, n.text, n.ago)
		}
	}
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
	i18ntest.Speak(t, "de", i18ntest.Messages{T: &locale.T, Assets: locale.Assets()}, i18ntest.Messages{T: &shelllocale.Desktop, Assets: shelllocale.Assets()})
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
				hs := newHarness(t, shelf(t), setup{style: scaled(l, size.scale)})
				win := hs.Frames(hs.c.Root(), size.w, size.h)
				shot := func(name string) {
					t.Helper()
					win.Draw()
					win.Within(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, size.w))
				}
				if size.w == 420 {
					shot("list")
					hs.Do(func() { hs.c.Open("travel/coast.md") })
					shot("note")
					return
				}
				hs.Do(func() { hs.c.page.open("travel/coast.md") })
				hs.Do(hs.c.list.mark)
				shot("window")
				if size.w == 720 {
					hs.Do(func() { hs.c.panes.ToggleSidebar(nil) })
					shot("sidebar")
					return
				}
				hs.Do(func() {
					find := hs.c.page.note.Find
					find.OpenReplace()
					find.Query.SetText("the")
				})
				shot("find")
				hs.Do(func() {
					hs.c.page.note.Dismiss()
					hs.c.panes.ToggleList(nil)
				})
				shot("alone")
			})
		}
	}
}

// The handles of a block stand beside it while the pointer is on it.
func TestTheHandlesOfABlockLayOut(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, shelf(t), setup{style: looks[0].style})
	win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
	hs.Do(func() { hs.c.page.open("travel/coast.md") })
	hs.Do(hs.c.list.mark)
	win.Draw()
	hs.Do(func() {
		labels := treetest.All[*widget.RichLabel](hs.c.page.root)
		over := slices.IndexFunc(labels, func(l *widget.RichLabel) bool { return strings.HasPrefix(l.Text(), "Before we go") })
		treetest.Pointer(hs.c.Root(), labels[over], windowWidth, windowHeight)
	})
	win.Draw()
	win.Shot(goldens, fmt.Sprintf("handles-%s-%d", looks[0].name, windowWidth))
}

func TestTheHandlesHaveRoomAtEveryScale(t *testing.T) {
	for _, scale := range []config.ScaleFactor{1, 1.25, 2} {
		hs := newHarness(t, shelf(t), setup{style: scaled(looks[0], scale)})
		width, height := hs.c.cfg.Px(windowWidth), hs.c.cfg.Px(windowHeight)
		hs.Do(func() { hs.c.page.open("travel/coast.md") })
		hs.lay(width, height)
		at := -1
		hs.Do(func() {
			text := hs.c.page.note.Text
			text.OnBlockHovered = func(i int) { at = i }
			labels := treetest.All[*widget.RichLabel](text)
			treetest.Pointer(hs.c.Root(), labels[1], width, height)
		})
		if at != 1 {
			t.Errorf("at %v the handles stand beside block %d, want 1", scale, at)
		}
	}
}

// kinds is a note with a block of every kind that stands out.
const kinds = `# Moving the bakery

[TOC]

## What is decided

> [!IMPORTANT]
> The new oven comes on **14 March**. Ask [Ada Lovelace](lys:contact/book/ada) to be there. #move

<details open>
<summary>Who carries what</summary>

- [x] Tables, on [Fri, Mar 13](lys:day/2026-03-13)
- [ ] The mixer

</details>

---

## The lights

` + "```go\nfunc on(room string) bool { return room != \"cellar\" }\n```" + `

[Ovens for small bakeries](https://example.org/ovens "card")

### In the cellar

> [!TIP]
> Leave the cellar for last.
`

func TestAPageOfEveryKindLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		hs := newHarness(t, func(s *served) { s.written(t, "bakery.md", kinds, time.Hour) }, setup{style: l.style})
		win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
		hs.Do(func() { hs.c.page.open("bakery.md") })
		hs.Do(hs.c.list.mark)
		win.Draw()
		win.Shot(goldens, fmt.Sprintf("kinds-%s-%d", l.name, windowWidth))
	}
}

// A picture larger than the text is wide takes the whole width of it.
func TestALargePictureFillsTheText(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, func(s *served) {
		if err := os.WriteFile(filepath.Join(s.Dir, "bay.png"), photo(t, 1600, 640), 0o600); err != nil {
			t.Fatal(err)
		}
		s.written(t, "bay.md", "# The bay\n\nEarly, before the ferry.\n\n![The bay in the morning](bay.png)\n\nThe tide was out.\n", time.Hour)
	}, setup{style: looks[1].style})
	win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
	hs.Do(func() { hs.c.panes.ToggleList(nil) })
	win.Draw()
	win.Shot(goldens, fmt.Sprintf("wide-%s-%d", looks[1].name, windowWidth))
}

// The notes that link to one are under its text, however many there are.
func TestWhatLinksToANoteLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	hs := newHarness(t, func(s *served) {
		s.written(t, "plan.md", "# Release\n\nAfter the [walk](coast.md), see [[Bread]].\n", time.Hour)
		s.written(t, "coast.md", "# Walk along the coast\n\nBack in time for the [release](plan.md).\n", 2*time.Hour)
		s.written(t, "bread.md", "# Bread\n\nFor the [[release]].\n", 3*time.Hour)
		s.written(t, "work/meeting.md", "# Everything that was said at the meeting in March about the release\n\n[[Release]]\n", 4*time.Hour)
		s.written(t, "tea.md", "# Tea\n\nOnce the [[release]] is out.\n", 5*time.Hour)
	}, setup{style: looks[1].style})
	for _, w := range []int{windowWidth, 420} {
		win := hs.Frames(hs.c.Root(), w, 700)
		hs.Do(func() { hs.c.Open("plan.md") })
		win.Draw()
		win.Within("links", hs.c.Root())
		win.Shot(goldens, fmt.Sprintf("links-%s-%d", looks[1].name, w))
	}
	hs.Named("a note that others link to", hs.c.page.root)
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

// What opens over a note is whole and reads well with long words, at every
// scale.
func TestWhatOpensOverANoteLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	for _, l := range looks {
		for _, scale := range []config.ScaleFactor{1, 1.25, 2} {
			t.Run(fmt.Sprintf("%s-%v", l.name, scale), func(t *testing.T) {
				hs := newHarness(t, shelf(t), setup{style: scaled(l, scale), calendar: calendartest.New(t, now, calendartest.Silent{})})
				hs.lay(hs.c.cfg.Px(windowWidth), hs.c.cfg.Px(windowHeight))
				shot := func(name string, content widget.Widget) *windowtest.Frames {
					t.Helper()
					var w, h int
					under := widget.NewBox(widget.Column, 0, 0)
					hs.Run(func() {
						under.SetElement("window")
						under.AddClass("notes-client")
						under.AttachStylesheet(hs.c.cfg.Sheet)
						under.Append(content, true)
						w = under.Measure(widget.Row, widget.Unknown).Nat
						h = under.Measure(widget.Column, w).Nat
					})
					win := hs.Frames(under, w, h)
					win.Within(name, content)
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, int(scale*100)))
					return win
				}
				over := func(open func(e *widget.BlockEditor)) widget.Widget {
					t.Helper()
					hs.Do(func() { open(hs.c.page.note.Text) })
					if len(hs.surface.Shown) == 0 {
						t.Fatal("nothing opened")
					}
					return hs.surface.Shown[len(hs.surface.Shown)-1]
				}
				hs.Do(hs.c.focusNote)
				shot("bar", over(func(e *widget.BlockEditor) {
					r := &widget.Router{Root: hs.c.Root()}
					if err := r.SetFocus(e); err != nil {
						t.Fatal(err)
					}
					e.Select(0, 4)
					e.PressEnd()
				}))
				slash := shot("slash", over(func(e *widget.BlockEditor) {
					r := &widget.Router{Root: hs.c.Root()}
					if err := r.SetFocus(e); err != nil {
						t.Fatal(err)
					}
					e.SetCaret(len(e.Text()))
					r.KeyAction(widget.KeyEnter, 0)
					widget.ArrangeOwn(hs.c.Root(), render.Rect{W: hs.c.cfg.Px(windowWidth), H: hs.c.cfg.Px(windowHeight)})
					r.Type('/')
				}))
				if scale == 1 {
					page := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
					last := len(hs.surface.Shown) - 1
					page.Over(slash, hs.surface.Anchors[last])
					page.Shot(goldens, "slash-open-"+l.name)
				}
				typing := func(text string) widget.Widget {
					return over(func(e *widget.BlockEditor) {
						r := &widget.Router{Root: hs.c.Root()}
						if err := r.SetFocus(e); err != nil {
							t.Fatal(err)
						}
						e.SetCaret(len(e.Text()))
						for _, c := range text {
							r.Type(c)
						}
					})
				}
				shot("notes", typing(" [["))
				shot("title", over(func(e *widget.BlockEditor) { e.PasteContent(transfer.TextMimes()[0], []byte(soupPage)) }))
				shot("offer", over(func(e *widget.BlockEditor) {
					e.SetDocument(richtext.ReadMarkdown("- [ ] Karten für die Fähre kaufen"))
					e.SetCaret(len([]rune(e.Text())))
					e.Insert(" on Friday 5pm")
				}))
				hs.Do(func() { hs.c.page.more.OnClick() })
				var menu widget.Widget
				hs.Run(func() {
					menu = widget.NewMenu(hs.c.cfg.Face(styling.Body), hs.surface.Menu...)
				})
				shot("menu", menu)
				hs.Do(hs.c.createFolder)
				hs.Run(func() {
					entry := treetest.First[*widget.Entry](t, hs.Popovers[0].Content)
					entry.SetText(".geheim")
					entry.OnActivate(entry.Text())
				})
				hs.Settle()
				shot("folder", hs.Asked().Content)
			})
		}
	}
}

func TestEveryControlIsNamedForAScreenReader(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, shelf(t), setup{})
	for _, w := range []int{windowWidth, 720, 420} {
		hs.lay(w, windowHeight)
		hs.Named(fmt.Sprintf("the window at %d", w), hs.c.Root())
	}
	hs.lay(windowWidth, windowHeight)
	hs.Do(func() { hs.c.page.note.Find.OpenReplace() })
	hs.Named("the search in a note", hs.c.page.root)
	hs.Do(hs.c.createFolder)
	hs.Named("the question for a folder", hs.Asked().Content)
}
