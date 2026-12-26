package settings

import (
	"fmt"
	"image/color"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// geometryYAML gives every list and card editor items to lay out, and
// sets the wallpaper's cycling directory, so its revealed rows are shown.
func geometryYAML(t *testing.T) string {
	t.Helper()
	pictures := t.TempDir()
	wall := filepath.Join(pictures, "a.png")
	for _, path := range []string{wall, filepath.Join(pictures, "b.png")} {
		savePNG(t, path, solidImage(8, 8, color.RGBA{B: 0xff, A: 0xff}))
	}
	return `
bar:
  layout:
    - monitor: "*"
      show: true
      left: [clock, {name: sys, modules: [cpu, ram]}]
      right: [battery]
osd:
  presets:
    - id: saved
      label: Saved
thresholds:
  battery:
    - below: 20
      icon-color: red
wallpaper:
  cycling-directory: ` + pictures + `
  monitors:
    - name: DP-1
      wallpaper: ` + wall + `
`
}

// pageCheck is a property every page of a styled window holds, checked
// on each page as it is laid out; done checks what the pages hold
// together.
type pageCheck struct {
	visit func(t *testing.T, w *window)
	done  func(t *testing.T)
}

// sweepW and sweepH are the window size the page sweep lays every page
// out at, tall enough to hold all of it.
const sweepW, sweepH = 1400, 6000

// Every page of a styled window no service answers, shown in turn and
// laid out tall enough to hold all of it, holds every pageCheck. The
// pages are built and laid out once for all of them.
func TestEveryLaidOutPageHoldsThePageChecks(t *testing.T) {
	registerAppShortcuts(t, recorderShortcuts)
	w := styledWindowOf(servicelessKit(t))
	accent := namedColor(themed(w.k, gapBox(widget.Column)), css.AccentColor)
	checks := []pageCheck{pagesWithoutTheirServicesSaySoInOneCardState(), sectionHeadersCarryNoTextButton(), modeTogglesAreInsetLinks(accent), controlRowsShareHeightCentreAndGap(), pagesCarryNoMargins(), cardFieldsLineUp(), tabReachesEveryControl(w), trashIconsShareTheErrorColor(), rowsAreTheRowType("Start recording", "Push to talk"), resetPlacement(), spinsEndOnTheControlEdgeAtOneWidth(), sliderSectionsShareOneValueColumn(), sliderRowsReadTheirValueOnce(), choicesFollowTheSegmentRule(), oneRelatedSectionLast(), rowTitlesDifferInASection(), listsEndWithTheirLabelledAdd()}
	for _, sec := range w.sections {
		for _, p := range sec.pages {
			w.show(p.id)
			w.root.Arrange(render.Rect{W: sweepW, H: sweepH})
			for _, c := range checks {
				c.visit(t, w)
			}
		}
	}
	for _, c := range checks {
		if c.done != nil {
			c.done(t)
		}
	}
}

// walkOwn visits the window's own widgets under w: a chip's inside, and a
// segmented control's joined segments, are lys-ui's, and a live
// preview's surface is lys-shell's.
func walkOwn(w widget.Widget, visit func(widget.Widget)) {
	visit(w)
	if othersInside(w) {
		return
	}
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range c.Children() {
			walkOwn(k, visit)
		}
	}
}

// othersInside reports a widget whose inside is not the window's own.
func othersInside(w widget.Widget) bool {
	switch behind(w).(type) {
	case *widget.Chip, *widget.ToggleGroup, *widget.ShortcutRecorder, *keycaps, *livePreview:
		return true
	}
	return false
}

// role is a widget's accessible role, false for one without.
func role(w widget.Widget) (widget.Role, bool) {
	r, ok := w.(interface{ Role() widget.Role })
	if !ok {
		return 0, false
	}
	return r.Role(), true
}

// fieldSized reports a control of the field height: an entry or a
// spin, a dropdown, a button (a color button among them).
func fieldSized(w widget.Widget) bool {
	switch w.(type) {
	case *widget.Button, *widget.ColorButton:
		return true
	}
	r, ok := role(w)
	return ok && (r == widget.RoleEntry || r == widget.RoleComboBox)
}

// shown is a widget laid out and visible.
func shown(w widget.Widget) bool {
	v, ok := w.(interface{ Visible() bool })
	b, hasBounds := w.(widget.Boundser)
	return ok && v.Visible() && hasBounds && b.Bounds().W > 0 && b.Bounds().H > 0
}

// rowBox is a box laying its children out side by side.
type rowBox interface {
	Axis() widget.Axis
	Children() []widget.Widget
}

// Every row of controls on every page lines them up the same way: the
// controls share the row's centre line, the field controls (entries,
// spins, dropdowns, buttons) one height, and neighbouring controls sit
// the theme's spacing apart.
func controlRowsShareHeightCentreAndGap() pageCheck {
	gap := widget.Current().Spacing
	rows := 0
	visit := func(t *testing.T, w *window) {
		id := w.pageID
		walkOwn(w.page, func(x widget.Widget) {
			row, ok := x.(rowBox)
			if !ok || row.Axis() != widget.Row || !shown(x) || othersInside(x) {
				return
			}
			var prev widget.Boundser
			var fieldH, centre, controls int
			for _, kid := range row.Children() {
				if _, ok := role(kid); !ok || !shown(kid) {
					prev = nil
					continue
				}
				controls++
				b := kid.(widget.Boundser).Bounds()
				c := b.Y + b.H/2
				if controls == 1 {
					centre = c
				} else if d := c - centre; d < -1 || d > 1 {
					t.Errorf("%s: %T at %v is off its row's centre line y=%d", id, kid, b, centre)
				}
				if fieldSized(kid) {
					if fieldH == 0 {
						fieldH = b.H
					} else if b.H != fieldH {
						t.Errorf("%s: %T is %dpx tall beside a %dpx control", id, kid, b.H, fieldH)
					}
				}
				if prev != nil {
					if p := prev.Bounds(); b.X-(p.X+p.W) != gap {
						t.Errorf("%s: %T sits %dpx after its neighbour, want the theme's %dpx", id, kid, b.X-(p.X+p.W), gap)
					}
				}
				prev = kid.(widget.Boundser)
			}
			if controls > 1 {
				rows++
			}
		})
	}
	return pageCheck{visit: visit, done: func(t *testing.T) {
		if rows == 0 {
			t.Error("no page laid out a row of several controls")
		}
	}}
}

// No widget on a page carries a margin of its own: spacing comes from
// the boxes' gaps and lys-ui's own padding.
func pagesCarryNoMargins() pageCheck {
	return pageCheck{visit: func(t *testing.T, w *window) {
		walkOwn(w.page, func(x widget.Widget) {
			if m, ok := x.(interface{ Margin() render.Insets }); ok && m.Margin() != (render.Insets{}) {
				t.Errorf("%s: %T carries the margin %+v", w.pageID, x, m.Margin())
			}
		})
	}}
}

// A card's fields line up: the controls that take a field's spare width
// start at one x, its identity's too, and its fields sit the theme's
// spacing apart. The layout's zones sit side by side in the bar's order.
func cardFieldsLineUp() pageCheck {
	gap := widget.Current().Spacing
	sideBySide := func(t *testing.T, id, what string, ws []widget.Widget) {
		t.Helper()
		if len(ws) != zoneCount {
			t.Fatalf("%s: %d %s, want one per zone", id, len(ws), what)
		}
		for i := 1; i < len(ws); i++ {
			a, b := ws[i-1].(widget.Boundser).Bounds(), ws[i].(widget.Boundser).Bounds()
			if b.Y != a.Y || b.X < a.X+a.W {
				t.Errorf("%s: %s %d at %+v does not follow %d at %+v on its line", id, what, i, b, i-1, a)
			}
		}
	}
	checked := map[string]bool{}
	visit := func(t *testing.T, w *window) {
		id, page := w.pageID, w.page
		switch id {
		case thresholdsPageID:
			body := treetest.WithClass(page, "card-form-body")[0].(*widget.Box)
			rows := body.Children()
			for i := 1; i < len(rows); i++ {
				a, b := rows[i-1].(widget.Boundser).Bounds(), rows[i].(widget.Boundser).Bounds()
				if b.Y-(a.Y+a.H) != gap {
					t.Errorf("%s: card fields %d and %d sit %dpx apart, want %d", id, i-1, i, b.Y-(a.Y+a.H), gap)
				}
			}
			checked[id] = true
		case "wallpaper":
			ed := partsIn[*monitorWallpapers](page)[0]
			box, pick, detail := ed.root.Bounds(), ed.picker.Bounds(), ed.detail.Bounds()
			if pick.W != box.W || pick.X != box.X {
				t.Errorf("%s: the monitor picker spans x %d..%d of the editor's %d..%d", id, pick.X, pick.X+pick.W, box.X, box.X+box.W)
			}
			if detail.Y < pick.Y+pick.H {
				t.Errorf("%s: the display's settings start at y=%d, inside the picker ending at %d", id, detail.Y, pick.Y+pick.H)
			}
			checked[id] = true
		case "bar":
			sideBySide(t, id, "layout zones", treetest.WithClass(page, "layout-zone-items"))
			checked[id] = true
		}
	}
	return pageCheck{visit: visit, done: func(t *testing.T) {
		if len(checked) != 3 {
			t.Errorf("checked %v, want the thresholds, wallpaper and bar pages", checked)
		}
	}}
}

// A custom color shows its color button after the token dropdown at the
// dropdown's height, on the row's centre line, the theme's spacing
// apart: the button is lys-ui's outline icon button, not a bare swatch.
func TestCustomColorButtonMatchesItsDropdown(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    icon-color: \"#123456\"\n")
	c := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.icon-color")).widget())
	apptheme.New(k.store.svc.Config()).Attach(c.root.Box)
	widget.SizeWithinAsChild(c.root.Box, widget.Size{W: 600, H: 200})
	widget.ArrangeAsChild(c.root.Box, render.Rect{W: 600, H: 200})
	if !c.swatch.root.Visible() {
		t.Fatal("a custom color hides its color button")
	}
	b, d := c.swatch.root.Bounds(), c.drop.Bounds()
	if b.H != d.H {
		t.Errorf("the color button is %dpx tall beside the %dpx dropdown", b.H, d.H)
	}
	if b.Y+b.H/2 != d.Y+d.H/2 {
		t.Errorf("the color button's centre y=%d is off the dropdown's y=%d", b.Y+b.H/2, d.Y+d.H/2)
	}
	if gap := b.X - (d.X + d.W); gap != widget.Current().Spacing {
		t.Errorf("the color button sits %dpx after the dropdown, want the theme's %dpx", gap, widget.Current().Spacing)
	}
}

// longPath is a wallpaper path far longer than a path field, under
// longPathHead.
const (
	longPathHead = "/home/"
	longPath     = longPathHead + "someone/Pictures/wallpapers/landscapes/mountains-at-dawn-ultrawide.png"
)

// pathPagesYAML sets every path row of the wallpaper and login pages to
// a long path.
const pathPagesYAML = `
wallpaper:
  wallpaper: ` + longPath + `
  cycling-directory: /home/someone/Pictures/wallpapers/a-very-long-directory-name
login:
  background-mode: image
  background-image: ` + longPath + `
`

// narrowWindowWidth is the narrowest window every settings page fits.
const narrowWindowWidth = 760

// pathPages are the pages holding a path row.
var pathPages = []string{"wallpaper", "lock"}

// desktop is the font a settings window lays out under: the face, and
// the desktop font size that is its rem. The zero desktop is the test
// binary's own, Go Regular at lys-ui's 16px rem.
type desktop struct {
	name, family string
	pt           float64
}

// narrowDesktops are the desktops every path page must fit a narrow
// window on: the user's monospace 10pt, and GNOME's 11pt in the
// monospace face and the config's default sans.
var narrowDesktops = []desktop{
	{"10pt JetBrains Mono", "JetBrainsMono Nerd Font", 10},
	{"11pt JetBrains Mono", "JetBrainsMono Nerd Font", 11},
	{"11pt Inter", "Inter", 11},
}

// apply puts k and the rem on d for the rest of the test.
func (d desktop) apply(t *testing.T, k *kit) {
	t.Helper()
	if d.family == "" {
		return
	}
	face, err := app.Font(d.family, 14)
	if err != nil {
		t.Fatalf("%s: %v", d.name, err)
	}
	k.face, k.mono = app.FontFallback(face), app.FontFallback(face)
	rem := widget.RootFontSize()
	widget.SetRootFontSize(d.pt * 96 / 72)
	t.Cleanup(func() { widget.SetRootFontSize(rem) })
}

// laidOutPage shows the page id of a styled window w pixels wide, laid
// out the way the window lays it out, and returns the window.
func laidOutPage(t *testing.T, configYAML, id string, w int) *window {
	t.Helper()
	return laidOutPageOn(t, desktop{}, configYAML, id, w)
}

// laidOutPageOn is laidOutPage on desktop d.
func laidOutPageOn(t *testing.T, d desktop, configYAML, id string, w int) *window {
	t.Helper()
	return showLaidOut(styledWindowOn(t, d, configYAML), id, w)
}

// laidOutPageOf is laidOutPage over the kit k.
func laidOutPageOf(k *kit, id string, w int) *window {
	return showLaidOut(styledWindowOf(k), id, w)
}

func showLaidOut(win *window, id string, w int) *window {
	win.show(id)
	layOut(win, w)
	return win
}

// styledWindowOn is a window over configYAML on desktop d, styled by the
// config's theme, its pages shown without a transition: one to show
// page after page in.
func styledWindowOn(t *testing.T, d desktop, configYAML string) *window {
	t.Helper()
	k := testKit(t, configYAML)
	d.apply(t, k)
	return styledWindowOf(k)
}

// styledWindowOf is styledWindowOn over the kit k. Its timers run at
// once: a switch's cleanup, a rest's build ahead and the pages beside the
// open one, built ahead once the window is idle.
func styledWindowOf(k *kit) *window {
	cfg := k.store.svc.Config()
	theme := apptheme.New(cfg)
	win := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	win.stack.SetTransition(widget.StackNone, 0)
	theme.Attach(win.root)
	return win
}

// layOut lays win out w pixels wide the way the window lays it out.
func layOut(win *window, w int) {
	for range 2 {
		win.root.Arrange(render.Rect{W: w, H: win.k.px(windowHeight)})
	}
}

// pathFieldWidths are the widths of the path entries on win's page.
func pathFieldWidths(t *testing.T, win *window) []int {
	t.Helper()
	var widths []int
	for _, c := range partsIn[*fileEditor](win.page) {
		widths = append(widths, c.entry.root.Bounds().W)
	}
	if len(widths) == 0 {
		t.Fatalf("%s holds no path row", win.pageID)
	}
	return widths
}

// Every path field is one width, whatever its row's description and
// however narrow the window: the description gives way, not the field.
// Every page with a path row, the row and all, fits a narrow window on
// every desktop: no control reaches past its right edge. One window per
// desktop shows each path page in turn at both widths.
func TestPathFieldsShareOneWidthAndTheirPagesFitANarrowWindow(t *testing.T) {
	for _, d := range narrowDesktops {
		t.Run(d.name, func(t *testing.T) {
			win := laidOutPageOn(t, d, pathPagesYAML, pathPages[0], windowWidth)
			want := pathFieldWidths(t, win)[0]
			if want <= 0 {
				t.Fatalf("the path field is %dpx wide", want)
			}
			for _, id := range pathPages {
				win.show(id)
				for _, w := range []int{windowWidth, narrowWindowWidth} {
					layOut(win, w)
					for i, got := range pathFieldWidths(t, win) {
						if got != want {
							t.Errorf("%s at %dpx: path field %d is %dpx wide, want the %dpx every path field takes", id, w, i, got, want)
						}
					}
				}
				if past := overflow(t, win, narrowWindowWidth); len(past) > 0 {
					t.Errorf("%s at %dpx: these reach past the window: %v", id, narrowWindowWidth, past)
				}
			}
		})
	}
}

// overflow is the controls on win's page, laid out width wide, reaching
// past the window's right edge.
func overflow(t *testing.T, win *window, width int) []string {
	t.Helper()
	id := win.pageID
	var out []string
	controls := 0
	walkOwn(win.page, func(x widget.Widget) {
		if _, ok := role(x); !ok || !shown(x) {
			return
		}
		controls++
		if b := x.(widget.Boundser).Bounds(); b.X+b.W > width {
			out = append(out, fmt.Sprintf("%T at %v", x, b))
		}
	})
	if controls == 0 {
		t.Fatalf("the %s page laid out no control", id)
	}
	return out
}

// At styling scale 2 a page wider than the window, built ahead and
// hidden, leaves the narrow page open inside the window: the page stack
// is as wide as the page it shows, not as its widest. The window is as
// narrow as the open page allows, which the bar page needs more than.
func TestAWidePageBuiltAheadLeavesANarrowOpenPageInsideTheWindow(t *testing.T) {
	win := styledWindowOn(t, desktop{}, "styling:\n  scale: 2\n")
	win.show("osd")
	win.buildAhead(aheadPointed, "bar")
	layOut(win, windowWidth)
	wide, ok := win.pages["bar"]
	if !ok {
		t.Fatal("the bar page was not built ahead")
	}
	width := win.stack.Bounds().X + win.page.Measure(widget.Row, widget.Unknown).Min
	layOut(win, width)
	if got, room := wide.root.Measure(widget.Row, widget.Unknown).Min, width-win.stack.Bounds().X; got <= room {
		t.Fatalf("the bar page needs %dpx at scale 2, want it wider than the %dpx a %dpx window gives its pages", got, room, width)
	}
	if b := win.stack.Bounds(); b.X+b.W > width {
		t.Errorf("the page stack spans %v, past the %dpx window", b, width)
	}
	if past := overflow(t, win, width); len(past) > 0 {
		t.Errorf("osd at %dpx: these reach past the window: %v", width, past)
	}
}

func TestEveryPageFitsTheWindowAtStylingScaleTwo(t *testing.T) {
	registerAppShortcuts(t, recorderShortcuts)
	win := styledWindowOn(t, desktop{}, geometryYAML(t)+"styling:\n  scale: 2\n")
	width := win.k.px(windowWidth)
	pages := 0
	for _, sec := range win.sections {
		for _, p := range sec.pages {
			win.show(p.id)
			for _, d := range win.page.advanced {
				d.setOpen(true)
			}
			layOut(win, width)
			pages++
			if need, room := win.page.Measure(widget.Row, widget.Unknown).Min, width-win.stack.Bounds().X; need > room {
				t.Errorf("%s needs %dpx at scale 2, past the %dpx the window gives its pages", p.id, need, room)
			}
			if past := overflow(t, win, width); len(past) > 0 {
				t.Errorf("%s at %dpx: these reach past the window: %v", p.id, width, past)
			}
		}
	}
	if pages == 0 {
		t.Fatal("the window shows no page")
	}
}

// cutTitles are the shown row titles under page narrower than their
// text.
func cutTitles(page widget.Widget) []*widget.Label {
	unbounded := widget.Size{W: 1 << 20, H: 1 << 20}
	var cut []*widget.Label
	for _, row := range partsIn[*fieldRow](page) {
		if l := treetest.WithClass(row.widget(), "title")[0].(*widget.Label); shown(l) && l.Bounds().W < widget.SizeWithin(l, unbounded).W {
			cut = append(cut, l)
		}
	}
	return cut
}

// The path field is the narrowest that still reads its path's head and
// file name at rest: a character less loses one of them.
func TestPathFieldIsTheNarrowestThatReads(t *testing.T) {
	win := laidOutPage(t, pathPagesYAML, "lock", windowWidth)
	twinWin := laidOutPage(t, pathPagesYAML, "lock", windowWidth)
	c, twin := partsIn[*fileEditor](win.page)[0], partsIn[*fileEditor](twinWin.page)[0]
	for _, f := range []*fileEditor{c, twin} {
		f.entry.root.SetWidthChars(pathEntryChars-1, pathEntryChars-1)
	}
	layOut(win, windowWidth)
	layOut(twinWin, windowWidth)
	if line, ok := restingLine(t, c.entry.root.Entry, twin.entry.root.Entry, longPath); ok && readsHeadAndFile(line, longPath) {
		t.Errorf("path fields %d characters wide still read %q; narrow them", pathEntryChars-1, line)
	}
}

// In a window too narrow for a row's title beside its control, the
// control wraps under the title: no title is cut and the row stays
// inside the window.
func TestNarrowRowsWrapTheirControlRatherThanCutTheirTitle(t *testing.T) {
	const tooNarrow = 640
	win := laidOutPageOn(t, narrowDesktops[1], pathPagesYAML, "lock", tooNarrow)
	if cut := cutTitles(win.page); len(cut) != 0 {
		t.Errorf("%d row titles cut at %dpx; their controls should wrap under them", len(cut), tooNarrow)
	}
	walkOwn(win.page, func(x widget.Widget) {
		if _, ok := partAt[*fieldRow](x); ok && shown(x) {
			if b := x.(widget.Boundser).Bounds(); b.X+b.W > tooNarrow {
				t.Errorf("a row reaches past the %dpx window: %v", tooNarrow, b)
			}
		}
	})
}

// Every source badge is its text and padding, centred on its label's
// line: an override's badge, on a row whose reset button makes the line
// taller, is as tall as a config value's on a plain row, at every scale.
func TestSourceBadgesAreOneHeightWhateverShareTheirLine(t *testing.T) {
	const declared = "bar:\n  inset-ends: 3\n  inset-edge: 2\n  layout:\n    - monitor: \"*\"\n      show: true\n      left: [clock]\n"
	for _, scale := range []string{"1", "1.25", "2"} {
		k := testKit(t, declared+"styling:\n  scale: "+scale+"\n")
		if err := k.store.set("bar.layout", k.store.value("bar.layout")); err != nil {
			t.Fatal(err)
		}
		cfg := k.store.svc.Config()
		win := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
		win.stack.SetTransition(widget.StackNone, 0)
		apptheme.New(cfg).Attach(win.root)
		win.show("bar")
		for _, d := range win.page.advanced {
			d.setOpen(true)
		}
		layOut(win, 1400)
		heights := map[string]int{}
		for _, row := range win.page.rows {
			if !row.badge.Visible() {
				continue
			}
			b := row.badge.Bounds()
			if lb := row.badge.Measure(widget.Column, b.W); b.H != lb.Nat {
				t.Errorf("scale %s: %s's badge is %dpx tall, its content %dpx", scale, row.path, b.H, lb.Nat)
			}
			heights[row.path] = b.H
		}
		for _, path := range []string{"bar.layout", "bar.inset-ends", "bar.inset-edge"} {
			if _, ok := heights[path]; !ok {
				t.Fatalf("scale %s: %s shows no badge: %v", scale, path, heights)
			}
		}
		if heights["bar.layout"] != heights["bar.inset-ends"] || heights["bar.inset-ends"] != heights["bar.inset-edge"] {
			t.Errorf("scale %s: badge heights %v", scale, heights)
		}
	}
}

// Every segment of a segmented control holds its label centred, the label
// its text's width, at scales 1, 1.25 and 2.
func TestSegmentLabelsAreCentredInTheirSegments(t *testing.T) {
	for _, scale := range []string{"1", "1.25", "2"} {
		win := laidOutPage(t, "styling:\n  scale: "+scale+"\n", "bar", 1400)
		for _, d := range win.page.advanced {
			d.setOpen(true)
		}
		layOut(win, 1400)
		segmented := treetest.All[*widget.ToggleGroup](win.page)
		if len(segmented) == 0 {
			t.Fatal("the Bar page shows no segmented control")
		}
		for _, c := range segmented {
			if c.Bounds().Empty() {
				continue
			}
			for _, b := range treetest.All[*widget.ToggleButton](c) {
				l := treetest.First[*widget.Label](t, b)
				bb, lb := b.Bounds(), l.Bounds()
				if nat := l.Measure(widget.Row, widget.Unknown).Nat; lb.W != nat {
					t.Errorf("scale %s: %q is laid out %dpx wide, its text %dpx", scale, l.Text(), lb.W, nat)
				}
				if dx, dy := (2*lb.X+lb.W)-(2*bb.X+bb.W), (2*lb.Y+lb.H)-(2*bb.Y+bb.H); dx < -1 || dx > 1 || dy < -1 || dy > 1 {
					t.Errorf("scale %s: %q at %v is off the centre of its segment %v", scale, l.Text(), lb, bb)
				}
			}
		}
	}
}

// choicesFollowTheSegmentRule checks that every closed choice on a page,
// a field's or one a panel builds, is segments when its options fit them
// (fitsSegments) and a dropdown when they do not; a live list of devices
// stays a dropdown whatever its length, and the bar layouts' tabs switch
// views rather than choose a value.
func choicesFollowTheSegmentRule() pageCheck {
	return pageCheck{visit: func(t *testing.T, w *window) {
		live := map[*widget.Dropdown]bool{}
		for _, p := range treetest.All[*choicePick](w.page) {
			if p.live {
				live[p.drop] = true
			}
		}
		for _, d := range treetest.All[*widget.Dropdown](w.page) {
			if shown(d) && !live[d] && fitsSegments(d.Items()) {
				t.Errorf("%s: the dropdown of %q fits segments", w.pageID, d.Items())
			}
		}
		for _, g := range treetest.All[*widget.ToggleGroup](w.page) {
			if g.HasClass(barLayoutTabs) {
				continue
			}
			if labels := treetest.Labels(g); !fitsSegments(labels) {
				t.Errorf("%s: the segments %q do not fit segments", w.pageID, labels)
			}
		}
	}}
}

// cardLines are how many cards each line of c holds, top to bottom.
func cardLines(c *choiceCards) []int {
	var ys []int
	count := map[int]int{}
	for _, card := range c.cards {
		y := card.Bounds().Y
		if count[y] == 0 {
			ys = append(ys, y)
		}
		count[y]++
	}
	slices.Sort(ys)
	out := make([]int, len(ys))
	for i, y := range ys {
		out[i] = count[y]
	}
	return out
}

// The Rounding cards on Fonts & Scale and Bar never leave one card alone
// on a line while another line holds several, at any window width.
func TestRoundingCardsLeaveNoCardAloneOnALine(t *testing.T) {
	for _, page := range []string{"fonts", "bar"} {
		for _, w := range []int{1400, 900, 760, 640} {
			win := laidOutPage(t, "", page, w)
			for _, d := range win.page.advanced {
				d.setOpen(true)
			}
			layOut(win, w)
			seen := 0
			for _, c := range partsIn[*choiceCards](win.page) {
				if len(c.cards) != len(roundingPictures) || c.root.Bounds().Empty() {
					continue
				}
				seen++
				lines := cardLines(c)
				if len(lines) > 1 && slices.Contains(lines, 1) && slices.Max(lines) > 1 {
					t.Errorf("%s at %dpx: the rounding cards lie %v to a line", page, w, lines)
				}
			}
			if seen == 0 {
				t.Errorf("%s at %dpx shows no rounding cards", page, w)
			}
		}
	}
}

func TestBalancedColumns(t *testing.T) {
	for _, tc := range []struct{ n, fit, want int }{
		{6, 7, 6},
		{6, 6, 6},
		{6, 5, 4},
		{6, 4, 4},
		{6, 2, 2},
		{6, 1, 1},
		{7, 6, 5},
		{16, 6, 6},
		{45, 6, 6},
		{5, 4, 3},
		{3, 2, 1},
		{4, 3, 2},
		{1, 0, 1},
	} {
		if got := balancedColumns(tc.n, tc.fit); got != tc.want {
			t.Errorf("%d cards, %d fitting: %d a line, want %d", tc.n, tc.fit, got, tc.want)
		}
	}
}

// Every picture card on the Theme page, the theme presets with the
// Appearance and Theme Provider cards, is one size at every window width.
func TestThemeCardsShareOneSizeWithThePictureCards(t *testing.T) {
	for _, w := range []int{1400, 760} {
		win := laidOutPage(t, "", "theme", w)
		sizes := map[widget.Size][]string{}
		presets := 0
		for _, c := range partsIn[*choiceCards](win.page) {
			if c.root.Bounds().Empty() {
				continue
			}
			if c.root.HasClass("theme-cards") {
				presets++
			}
			for _, card := range c.cards {
				b := card.Bounds()
				sz := widget.Size{W: b.W, H: b.H}
				sizes[sz] = append(sizes[sz], card.label)
			}
		}
		if presets != 1 {
			t.Fatalf("at %dpx the Theme page shows %d theme preset rows", w, presets)
		}
		if len(sizes) != 1 {
			t.Errorf("at %dpx the Theme page's picture cards differ in size: %v", w, sizes)
		}
		if _, ok := sizes[widget.Size{W: choiceCardW, H: win.k.choiceCardH()}]; !ok {
			t.Errorf("at %dpx no picture card is %dx%d: %v", w, choiceCardW, win.k.choiceCardH(), sizes)
		}
	}
}

// Picture cards choose their per-line count as part of the layout: a
// layout at any width, back and forth, leaves no layout pending above
// them.
func TestPictureCardsChooseTheirLinesWithoutAnotherLayout(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*choiceCards](fieldControl(k, k.store, field("styling.theme-provider", pictureChoice(themeProviderPictures))).widget())
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(c.widget(), false)
	wide, narrow := 5*choiceCardW+4*choiceCardGap, 3*choiceCardW+2*choiceCardGap
	for _, step := range []struct {
		w     int
		lines []int
	}{{wide, []int{5}}, {narrow, []int{3, 2}}, {wide, []int{5}}, {narrow, []int{3, 2}}} {
		widget.SizeWithin(root, widget.Size{W: step.w, H: 400})
		root.Arrange(render.Rect{W: step.w, H: 400})
		if widget.LayoutPending(root) {
			t.Errorf("at %dpx the cards left a layout pending", step.w)
		}
		if got := cardLines(c); !slices.Equal(got, step.lines) {
			t.Errorf("at %dpx the cards lie %v to a line, want %v", step.w, got, step.lines)
		}
	}
}
