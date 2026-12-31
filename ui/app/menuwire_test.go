package app_test

import (
	"fmt"
	"image"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// animates is the least time of wanting every frame that is an animation
// of motionTime rather than a timer about to ring on a busy machine.
const (
	motionTime = 400 * time.Millisecond
	animates   = motionTime / 3
)

// clickAt is a point of the 400 by 200 window over every opener.
var clickAt = image.Pt(100, 16)

func goFace(t *testing.T) *render.Typeface {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// menuScreen is a popupScreen with a menu open below a button in its window.
type menuScreen struct {
	*popupScreen
	t    *testing.T
	menu *app.MenuPopover
}

// openMenuScreen opens items' menu on the screen cfg declares, whose
// window's tree has the classes.
func openMenuScreen(t *testing.T, cfg popupScreenConfig, face render.Font, items []widget.MenuItem, classes ...string) menuScreen {
	t.Helper()
	root, button := widget.NewBox(widget.Column, 0, 0), widget.NewSpacer(200, 40)
	root.AddClass(classes...)
	root.Append(button, false)
	cfg.content, cfg.size = root, widget.Size{W: 240, H: 60}
	s := menuScreen{popupScreen: newPopupScreen(t, cfg), t: t}
	s.clickWindow(image.Pt(5, 5), evdev.BTNLeft)
	s.until(t, "the menu to open", func() bool {
		if s.menu == nil {
			m, err := s.a.OpenMenuPopover(s.win, app.MenuPopoverConfig{Anchor: button, Face: face, SizePx: 14, Items: items, Gap: widget.PopoverGap()})
			if err != nil {
				return false
			}
			s.menu = m
		}
		return s.shown(1)
	})
	return s
}

// card is where the menu at depth shows its card on the screen.
func (s menuScreen) card(depth int) (r image.Rectangle) {
	p := s.open()[depth]
	s.on(func() { r = p.onScreen(imageRect(s.menu.Card(depth))) })
	return r
}

// hover points at a row of the menu at depth, which opens its submenu, and
// returns where on the menu's surface.
func (s menuScreen) hover(depth, row int) (at image.Point) {
	s.t.Helper()
	p := s.open()[depth]
	s.on(func() {
		r := s.menu.Level(depth).RowBounds(row)
		at = image.Pt(r.X+r.W/2, r.Y+r.H/2)
	})
	s.enter(p.surface, at)
	s.until(s.t, fmt.Sprintf("submenu %d to open", depth+1), func() bool { return s.shown(depth + 2) })
	return at
}

func nestedItems() []widget.MenuItem {
	return []widget.MenuItem{
		{Label: "Open", OnClick: func() {}},
		{Label: "Recent", Items: []widget.MenuItem{
			{Label: "A longer file name.txt", OnClick: func() {}},
			{Label: "More", Items: []widget.MenuItem{{Label: "deep", OnClick: func() {}}}},
		}},
		{Label: "Quit", OnClick: func() {}},
	}
}

// Everything a widget opens in a popover, menus and their submenus, the
// lists of dropdowns and comboboxes, panels, shows and leaves without an
// animation frame until the application asks for motion, and then with
// one.
func TestWhatAWidgetOpensAnimatesOnlyWhenTheAppAsks(t *testing.T) {
	face := goFace(t)
	text := widget.TextFace{Font: face, Px: 14}
	openers := map[string]struct {
		build  func() widget.Widget
		button uint32
	}{
		"menu": {func() widget.Widget {
			b := widget.NewButton(widget.NewLabel(text, "Menu", 0), 0, 0)
			b.OnClick = func() { widget.OpenMenu(b, b, text, nestedItems(), widget.MenuOptions{Gap: widget.PopoverGap()}) }
			return b
		}, evdev.BTNLeft},
		"context menu": {func() widget.Widget {
			return widget.NewContextMenu(face, widget.NewSpacer(200, 40), nestedItems()...)
		}, evdev.BTNRight},
		"text menu": {func() widget.Widget { return widget.NewEntry(text, widget.Current().Text) }, evdev.BTNRight},
		"menu bar": {func() widget.Widget {
			return widget.NewMenuBar(text, widget.MenuBarMenu{Label: "A very wide file menu root", Items: nestedItems()})
		}, evdev.BTNLeft},
		"dropdown": {func() widget.Widget { return widget.NewDropdown(text, []string{"One", "Two", "Three"}, 0) }, evdev.BTNLeft},
		"combobox": {func() widget.Widget {
			return widget.NewCombobox(face, "Pick", widget.ComboboxOption[int]{Label: "One", Value: 1}, widget.ComboboxOption[int]{Label: "Two", Value: 2})
		}, evdev.BTNLeft},
		"date picker": {func() widget.Widget { return widget.NewDatePicker(face, "Pick a date") }, evdev.BTNLeft},
		"navigation menu": {func() widget.Widget {
			return widget.NewNavigationMenu(face, widget.NavigationMenuItem{Label: "A very wide components root", Content: widget.NewNavigationLinks(face, 1, widget.NavigationLink{Title: "Dialog"})})
		}, evdev.BTNLeft},
		"bar button": {func() widget.Widget {
			b := widget.NewBarButton(face, nil, "A very wide bar button")
			b.SetPopover(func() widget.Widget { return widget.NewSpacer(80, 60) })
			return b
		}, evdev.BTNLeft},
	}
	for name, opener := range openers {
		for motion, set := range map[string]func(*app.Application){
			"by default":           func(*app.Application) {},
			"under reduced motion": func(a *app.Application) { a.SetReducedMotion(true) },
			"with a motion set":    func(a *app.Application) { a.SetPopoverMotion(app.PopoverMotion{Enter: motionTime, Exit: motionTime}) },
		} {
			t.Run(name+" "+motion, func(t *testing.T) {
				root := widget.NewBox(widget.Column, 0, 0)
				root.Append(opener.build(), false)
				s := newPopupScreen(t, popupScreenConfig{width: 2000, content: root, size: widget.Size{W: 400, H: 200}})
				s.on(func() { set(s.a) })
				want := motion == "with a motion set"
				watch := func(what string, act func(), done func() bool) {
					t.Helper()
					s.on(func() { s.animated, s.wanted = 0, time.Time{} })
					act()
					s.until(t, what, done)
					at := time.Now()
					s.until(t, "the popover to settle", func() bool { return time.Since(at) > motionTime })
					var animated time.Duration
					s.on(func() { animated = s.animated })
					if got := animated >= animates; got != want {
						t.Errorf("%s: animated for %v, want an animation: %v", what, animated, want)
					}
				}
				watch("opening", func() { s.clickWindow(clickAt, opener.button) }, func() bool { return s.shown(1) })
				watch("closing", s.done, func() bool { return len(s.open()) == 0 })
			})
		}
	}
}

// A submenu's card stands against its parent menu's: its edge is the
// parent's, right of it, left of it where the screen ends, and with a
// theme's own margins, borders and shadows around the cards, at every
// depth. The pointer crosses from the row into it without closing it,
// and the root menu keeps its gap.
func TestASubmenusCardTouchesItsParents(t *testing.T) {
	const screen = 900
	for _, tc := range []struct {
		name   string
		window image.Point
		left   bool
		sheet  string
	}{
		{"to the right", image.Pt(100, 100), false, ""},
		{"to the left near the screen's edge", image.Pt(screen-200, 100), true, ""},
		{"to the right with margins", image.Pt(100, 100), false, menuSheet},
		{"to the left with margins", image.Pt(screen-200, 100), true, menuSheet},
	} {
		t.Run(tc.name, func(t *testing.T) {
			face := goFace(t)
			t.Cleanup(widget.AddStylesheet(tc.sheet, widget.StylePriorityUser).Remove)
			s := openMenuScreen(t, popupScreenConfig{width: screen, window: tc.window}, face, nestedItems())
			card, hover := s.card, s.hover
			if gap := card(0).Min.Y - (tc.window.Y + 40); gap != widget.PopoverGap()+margin(tc.sheet) {
				t.Errorf("the root menu keeps %d from its button, want the popover gap %d", gap, widget.PopoverGap())
			}
			for depth := range 2 {
				at := hover(depth, 1)
				parent, sub := card(depth), card(depth+1)
				left := sub.Min.X < parent.Min.X
				if depth == 0 && left != tc.left {
					t.Errorf("submenu %d at %v opened left of its parent at %v: %v, want %v", depth+1, sub, parent, left, tc.left)
				}
				gap, p, edge := sub.Min.X-parent.Max.X, s.open()[depth], parent.Max.X-1
				if left {
					gap, edge = parent.Min.X-sub.Max.X, parent.Min.X
				}
				if gap != 0 {
					t.Errorf("submenu %d at %v is %d from its parent at %v, want their edges together", depth+1, sub, gap, parent)
				}
				origin := p.screen.Min.Sub(p.geometry.Min)
				s.move(image.Pt(edge-origin.X, at.Y))
				s.leave(p.surface)
				child := s.open()[depth+1]
				into := image.Pt(sub.Min.X, origin.Y+at.Y)
				if left {
					into.X = sub.Max.X - 1
				}
				if !into.In(sub) {
					t.Fatalf("beside the row at %v lies no submenu %v", into, sub)
				}
				s.enter(child.surface, into.Sub(child.screen.Min).Add(child.geometry.Min))
				settled := time.Now()
				s.until(t, "the crossing to settle", func() bool { return time.Since(settled) > animates })
				if got := len(s.open()); got < depth+2 {
					t.Fatalf("crossing into submenu %d left %d menus open, want it open", depth+1, got)
				}
				s.leave(child.surface)
			}
		})
	}
}

// Submenus open the way their menu reads at every depth: to the left of a
// right-to-left one, whether its labels or the styles where it opened make
// it one, and to the right of any other.
func TestSubmenusOpenTheWayTheMenuReads(t *testing.T) {
	const mirrored = "mirrored"
	t.Cleanup(widget.AddStylesheet("."+mirrored+" { direction: rtl; }", widget.StylePriorityUser).Remove)
	items := func(leaf, group string) []widget.MenuItem {
		return []widget.MenuItem{{Label: leaf}, {Label: group, Items: []widget.MenuItem{{Label: leaf}, {Label: group, Items: []widget.MenuItem{{Label: leaf}}}}}}
	}
	for _, tc := range []struct {
		name    string
		items   []widget.MenuItem
		classes []string
		left    bool
	}{
		{"latin labels", items("Open", "Recent"), nil, false},
		{"hebrew labels", items("פתח", "אחרונים"), nil, true},
		{"latin labels in a right-to-left window", items("Open", "Recent"), []string{mirrored}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openMenuScreen(t, popupScreenConfig{width: 1800, window: image.Pt(800, 100)}, goFace(t), tc.items, tc.classes...)
			for depth := range 2 {
				s.leave(s.root)
				s.hover(depth, 1)
				parent, sub := s.card(depth), s.card(depth+1)
				if left := sub.Max.X == parent.Min.X; left != tc.left || !left && sub.Min.X != parent.Max.X {
					t.Errorf("submenu %d at %v beside %v opened left: %v, want %v", depth+1, sub, parent, left, tc.left)
				}
				s.leave(s.open()[depth].surface)
			}
		})
	}
}

// A root menu is one card, with one border and one margin, as a submenu of
// the same entries is.
func TestARootMenuIsOneCardAsASubmenuIs(t *testing.T) {
	t.Cleanup(widget.AddStylesheet(menuSheet, widget.StylePriorityUser).Remove)
	entries := []widget.MenuItem{{Label: "Open"}, {Label: "Quit"}}
	size := func(items []widget.MenuItem, depth int) image.Point {
		s := openMenuScreen(t, popupScreenConfig{width: 1800, window: image.Pt(800, 100)}, goFace(t), items)
		for at := range depth {
			s.hover(at, 0)
		}
		return s.open()[depth].geometry.Size()
	}
	root, sub := size(entries, 0), size([]widget.MenuItem{{Label: "More", Items: entries}}, 1)
	if root != sub {
		t.Errorf("a root menu takes %v and a submenu of the same entries %v", root, sub)
	}
}

// A popover's card springs to a new size only in a popover that moves:
// an instant one, a menu by default, takes it at once.
func TestACardSpringsToItsSizeOnlyWherePopoversMove(t *testing.T) {
	motion := app.PopoverMotion{Enter: 200 * time.Millisecond}
	for _, tc := range []struct {
		name string
		set  app.PopoverMotion
		wrap func(card widget.Widget) (content widget.Widget, own bool)
		want widget.LayoutMotion
	}{
		{"instant", app.PopoverMotion{}, func(c widget.Widget) (widget.Widget, bool) { return c, false }, widget.LayoutMotionNone},
		{"moving", motion, func(c widget.Widget) (widget.Widget, bool) { return c, false }, widget.LayoutMotionSmooth},
		{"a card of its own, still", motion, func(c widget.Widget) (widget.Widget, bool) {
			rev := widget.NewRevealer(c)
			rev.SetDuration(0)
			rev.SetRevealed(true)
			return rev, true
		}, widget.LayoutMotionNone},
		{"a card of its own, moving", app.PopoverMotion{}, func(c widget.Widget) (widget.Widget, bool) {
			rev := widget.NewRevealer(c)
			rev.SetRevealed(true)
			return rev, true
		}, widget.LayoutMotionSmooth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := widget.NewSpacer(200, 40)
			s := newPopupScreen(t, popupScreenConfig{width: 900, content: root, size: widget.Size{W: 200, H: 40}})
			card := widget.NewBox(widget.Column, 0, 0)
			card.Append(widget.NewSpacer(80, 60), false)
			content, own := tc.wrap(card)
			var err error
			var got widget.LayoutMotion
			s.on(func() {
				s.a.SetPopoverMotion(tc.set)
				_, err = s.a.OpenPopover(s.win, app.PopoverConfig{Anchor: root, Content: content, OwnMotion: own, Dismissal: app.PopoverSticky})
				got = card.LayoutMotion()
			})
			if err != nil || got != tc.want {
				t.Errorf("layout motion %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

// A popover's place follows its anchor's as the window lays it out anew,
// and it stays against it as the output changes; a compositor that cannot
// place a popup anew is asked for neither.
func TestAnOpenPopoverFollowsItsAnchorInTheWindow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		shell   uint32
		follows bool
	}{
		{"placed anew", 3, true},
		{"placed once", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, anchor, after := widget.NewSpacer(100, 40), widget.NewSpacer(60, 40), widget.NewSpacer(340, 40)
			root := widget.NewBox(widget.Row, 0, 0)
			for _, w := range []widget.Widget{before, anchor, after} {
				root.Append(w, false)
			}
			s := newPopupScreen(t, popupScreenConfig{width: 900, window: image.Pt(100, 100), content: root, size: widget.Size{W: 500, H: 40}, shell: tc.shell})
			var err error
			s.on(func() {
				_, err = s.a.OpenPopover(s.win, app.PopoverConfig{Anchor: anchor, Content: widget.NewSpacer(80, 60), Dismissal: app.PopoverSticky})
			})
			if err != nil {
				t.Fatal(err)
			}
			s.until(t, "the popover to open", func() bool { return s.shown(1) })
			centre := func(r image.Rectangle) int { return r.Min.X + r.Max.X }
			opened := s.open()[0]
			if got, want := centre(opened.screen), 2*(100+100+30); got != want || opened.reactive != tc.follows {
				t.Fatalf("it opened with its middle at %d/2, reactive %v; want %d/2 and %v", got, opened.reactive, want, tc.follows)
			}
			s.on(func() { before.SetSizeRequest(200, 40) })
			moved := func() bool { return centre(s.open()[0].screen) == 2*(100+200+30) }
			if tc.follows {
				s.until(t, "the popover to follow its anchor", moved)
				return
			}
			s.until(t, "the anchor to move", func() bool { return anchor.Bounds().X == 200 })
			if got := s.open()[0].screen; got != opened.screen {
				t.Errorf("it went from %v to %v", opened.screen, got)
			}
		})
	}
}

// emojiTarget is a button that takes an emoji.
type emojiTarget struct{ *widget.Button }

func (emojiTarget) Insert(string) {}

func TestTheEmojiChooserOpensBesideItsTarget(t *testing.T) {
	target := emojiTarget{widget.NewButton(widget.NewSpacer(200, 40), 0, 0)}
	s := newPopupScreen(t, popupScreenConfig{width: 900, window: image.Pt(100, 100), content: target, size: widget.Size{W: 400, H: 200}, shell: 3})
	var err error
	s.on(func() {
		s.a.SetTooltipFace(goFace(t))
		target.OnClick = func() { _, err = s.a.EmojiChooserForEntry(s.win, target) }
	})
	s.clickWindow(clickAt, evdev.BTNLeft)
	s.until(t, "the chooser to open", func() bool {
		if err != nil {
			t.Fatal(err)
		}
		return s.shown(1)
	})
}

// An open popover takes a new cap on its size at once, wider and
// narrower, and grows no further than its content asks for; the cap it has
// asks the compositor for nothing.
func TestAnOpenPopoverTakesANewMaxSize(t *testing.T) {
	root, content := widget.NewSpacer(400, 40), widget.NewLabel(widget.TextFace{Font: goFace(t), Px: 14}, "text that wraps where it is capped, and takes one line where it is not", 0)
	content.SetWrap(true)
	s := newPopupScreen(t, popupScreenConfig{width: 900, window: image.Pt(200, 100), content: root, size: widget.Size{W: 400, H: 40}})
	var pop *app.Popover
	var err error
	s.on(func() {
		pop, err = s.a.OpenPopover(s.win, app.PopoverConfig{Anchor: root, Content: content, Dismissal: app.PopoverSticky, MaxWidth: 120})
	})
	if err != nil {
		t.Fatal(err)
	}
	width := func() int { return s.open()[0].geometry.Dx() }
	var asked int
	s.on(func() { asked = widget.MeasureAsChild(content, widget.Row, widget.Unknown).Nat })
	if asked <= 200 {
		t.Fatalf("the text asks for %d, too little to be capped", asked)
	}
	s.until(t, "the popover to open", func() bool { return s.shown(1) })
	if got := width(); got != 120 {
		t.Fatalf("it opened %d wide, want its MaxWidth", got)
	}
	for _, step := range []struct{ cap, want int }{{200, 200}, {80, 80}, {asked + 100, asked}} {
		s.on(func() { pop.SetMaxSize(widget.Size{W: step.cap}) })
		s.until(t, fmt.Sprintf("the popover to be %d wide", step.want), func() bool { return width() == step.want })
	}
	s.on(func() {
		pop.SetMaxSize(widget.Size{W: asked + 100})
		if widget.LayoutPending(content) {
			t.Error("the cap it has lays the popover out again")
		}
		pop.Close()
		pop.SetMaxSize(widget.Size{W: 50})
		if widget.LayoutPending(content) {
			t.Error("a closed popover takes a new cap")
		}
	})
}

const (
	menuMargin = 7
	menuSheet  = "popover { margin: 7px 3px 9px 11px; border: 2px solid red; padding: 5px; box-shadow: 0 4px 24px black; }"
)

func margin(sheet string) int {
	if sheet == "" {
		return 0
	}
	return menuMargin
}

func imageRect(r render.Rect) image.Rectangle { return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H) }
