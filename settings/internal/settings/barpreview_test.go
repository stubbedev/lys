package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func previewedBar(t *testing.T, p *settingsPage) *widget.Bar {
	t.Helper()
	previews := partsIn[*livePreview](p)
	if len(previews) != 1 {
		t.Fatalf("the page holds %d previews, want one", len(previews))
	}
	bars := treetest.All[*widget.Bar](previews[0].widget())
	if len(bars) != 1 {
		t.Fatalf("the preview shows %v instead of one bar", treetest.Labels(previews[0].widget()))
	}
	return bars[0]
}

func previewedButton(t *testing.T, bar *widget.Bar, module string) *barview.Button {
	t.Helper()
	for _, w := range treetest.WithClass(bar, module) {
		if b := treetest.All[*barview.Button](w); len(b) == 1 {
			return b[0]
		}
	}
	t.Fatalf("the previewed bar has no %s button", module)
	return nil
}

func set(t *testing.T, k *kit, p *settingsPage, path string, v any) {
	t.Helper()
	if err := k.store.set(path, v); err != nil {
		t.Fatalf("set %s: %v", path, err)
	}
	p.refresh()
}

func TestTheBarPagePreviewsTheBarItsDraftDraws(t *testing.T) {
	k := testKit(t, "")
	p := buildPage(k, barPage(nil))
	bar := previewedBar(t, p)
	if bar.Edge() != widget.BarTop {
		t.Errorf("the default bar previews on the %v edge, want the top", bar.Edge())
	}
	if b := previewedButton(t, bar, "battery"); !b.HasClass("icon-only") || b.LabelShown() {
		t.Fatalf("the default battery previews %v, label shown %v: want its icon alone at rest", b.Classes(), b.LabelShown())
	}
	set(t, k, p, "modules.battery.label", "always")
	if b := previewedButton(t, previewedBar(t, p), "battery"); b.HasClass("icon-only") || !b.LabelShown() {
		t.Fatalf("label always previews the battery as %v, label shown %v", b.Classes(), b.LabelShown())
	}
	set(t, k, p, "bar.location", "left")
	set(t, k, p, "modules.battery.label", "never")
	set(t, k, p, "bar.button-variant", "block-prefix")
	bar = previewedBar(t, p)
	if bar.Edge() != widget.BarLeft {
		t.Errorf("bar.location left previews on the %v edge", bar.Edge())
	}
	b := previewedButton(t, bar, "battery")
	if !b.HasClass("icon-only") || !b.HasClass("block-prefix") {
		t.Errorf("label never under block-prefix previews the battery as %v", b.Classes())
	}
}

func TestABarItemPagePreviewsItsButton(t *testing.T) {
	k := testKit(t, "")
	p := buildPage(k, batteryPage(nil))
	bar := previewedBar(t, p)
	if got := treetest.All[*barview.Button](bar); len(got) != 1 {
		t.Fatalf("the battery page previews %d buttons, want its own alone", len(got))
	}
	if b := previewedButton(t, bar, "battery"); b.HasClass("label-only") {
		t.Fatalf("the default battery previews without its icon: %v", b.Classes())
	}
	set(t, k, p, "modules.battery.icon-show", false)
	if b := previewedButton(t, previewedBar(t, p), "battery"); !b.HasClass("label-only") {
		t.Errorf("icon-show off previews the battery as %v", b.Classes())
	}
}

func TestABarItemPreviewLabelsItsButtonInItsFormat(t *testing.T) {
	k := testKit(t, "")
	p := buildPage(k, batteryPage(nil))
	if got := previewedButton(t, previewedBar(t, p), "battery").Label().Text(); got != "45%" {
		t.Fatalf("the default battery format previews %q, want 45%%", got)
	}
	set(t, k, p, "modules.battery.format", "Bat {{ percent }}")
	if got := previewedButton(t, previewedBar(t, p), "battery").Label().Text(); got != "Bat 45" {
		t.Errorf("the format Bat {{ percent }} previews %q, want Bat 45", got)
	}
	set(t, k, p, "modules.battery.format", "Bat {{ percent")
	if got := previewedButton(t, previewedBar(t, p), "battery").Label().Text(); got != "" {
		t.Errorf("a format that does not parse previews %q, want the empty label lys-shell shows", got)
	}
}

func TestALayoutWithoutABarEverywherePreviewsNoBar(t *testing.T) {
	k := testKit(t, "bar:\n  layout:\n    - monitor: DP-1\n      show: true\n      center: [clock]\n")
	p := buildPage(k, barPage(nil))
	previews := partsIn[*livePreview](p)
	if len(previews) != 1 {
		t.Fatalf("the page holds %d previews, want one", len(previews))
	}
	if bars := treetest.All[*widget.Bar](previews[0].widget()); len(bars) != 0 {
		t.Error("a layout for DP-1 alone previews a bar on every monitor")
	}
	if st, want := firstPart[*inlineState](t, previews[0].widget()), locale.T().Get("settings-bar-preview-none"); st.kind != stateEmpty || st.Text() != want {
		t.Errorf("the preview says %v %q, want %q", st.kind, st.Text(), want)
	}
	set(t, k, p, "bar.layout", []any{map[string]any{"monitor": "*", "show": true, "center": []any{"clock"}}})
	previewedButton(t, previewedBar(t, p), "clock")
}

func TestAPreviewWhoseFontDoesNotLoadSaysWhy(t *testing.T) {
	k := testKit(t, "")
	err := errors.New("no font Sans in the tests")
	k.barFont = func(*config.Config) (render.Font, error) { return nil, err }
	p := buildPage(k, barPage(nil))
	previews := partsIn[*livePreview](p)
	if len(previews) != 1 || len(treetest.All[*widget.Bar](previews[0].widget())) != 0 {
		t.Fatal("a bar font that does not load still previews a bar")
	}
	st := firstPart[*inlineState](t, previews[0].widget())
	if want := locale.T().Get("settings-preview-failed"); st.kind != stateError || st.Text() != want || st.detail.Text() != err.Error() || shown(st.detail) {
		t.Errorf("the preview says %v %q over %q (shown %v), want %q over the font's error", st.kind, st.Text(), st.detail.Text(), shown(st.detail), want)
	}
}

// A preview that cannot be drawn is tried again whenever it is read again, and
// says anew only what is new.
func TestAPreviewIsDrawnOnceItsFontLoads(t *testing.T) {
	k := testKit(t, "")
	loads := k.barFont
	fails := func(why string) func(*config.Config) (render.Font, error) {
		return func(*config.Config) (render.Font, error) { return nil, errors.New(why) }
	}
	k.barFont = fails("no font Sans")
	p := buildPage(k, barPage(nil))
	preview := partsIn[*livePreview](p)[0]
	for _, c := range []struct {
		name    string
		barFont func(*config.Config) (render.Font, error)
		costs   bool
		bars    int
	}{
		{"the same failure", fails("no font Sans"), false, 0},
		{"another failure", fails("the font is cut short"), true, 0},
		{"a font that loads", loads, true, 1},
		{"the same font", loads, false, 1},
	} {
		k.barFont = c.barFont
		if cost := costOf(p, preview.configChanged); (cost != "") != c.costs {
			t.Errorf("%s: read again the preview costs %q, want a cost %v", c.name, cost, c.costs)
		}
		if got := len(treetest.All[*widget.Bar](preview.widget())); got != c.bars {
			t.Errorf("%s: the preview shows %d bars, want %d", c.name, got, c.bars)
		}
	}
}

// The installed apps read again redraw the dock's preview only where one it shows
// is another.
func TestTheDockPreviewIsDrawnAnewForTheAppsItShows(t *testing.T) {
	dockAppsFixture(t)
	k := testKit(t, "dock:\n  enabled: true\n  pinned: [firefox]\n")
	p := buildPage(k, dockPage(nil))
	preview := dockPagePreview(t, p)
	if cost := costOf(p, preview.configChanged); cost != "" {
		t.Errorf("the same apps cost %s", cost)
	}
	preview.apps = installedApps{}
	if cost := costOf(p, preview.configChanged); cost == "" {
		t.Error("the preview does not follow the apps")
	}
	if _, entries := previewedDock(t, p); entries[0].name != "firefox" {
		t.Errorf("without its app the pinned one is called %q", entries[0].name)
	}
}

func TestAPreviewWritesNoConfig(t *testing.T) {
	k := testKit(t, "")
	for _, spec := range []pageSpec{barPage(nil), batteryPage(nil), workspacesPage(compositor.Unknown), osdPage(nil), notificationsPage(nil), lockPage(nil), launcherPage(nil), themePage(nil), cavaPage(nil)} {
		p := buildPage(k, spec)
		p.refresh()
		p.close()
	}
	if got := runtimeFile(t, k); got != "" {
		t.Errorf("building and refreshing the previews wrote %q", got)
	}
}

func previewedWorkspaceLabels(t *testing.T, p *settingsPage) []string {
	t.Helper()
	strips := treetest.All[*widget.SegmentIndicator](previewedBar(t, p))
	if len(strips) != 1 || !strips[0].HasClass("workspaces") {
		t.Fatalf("the preview shows %d segment rows, want one workspace strip", len(strips))
	}
	var labels []string
	for _, w := range treetest.WithClass(strips[0], "workspace-label") {
		labels = append(labels, w.(*widget.Label).Text())
	}
	return labels
}

func TestTheWorkspacesPagePreviewsTheStripItsDraftDraws(t *testing.T) {
	k := testKit(t, "")
	p := buildPage(k, workspacesPage(compositor.Unknown))
	before := previewedWorkspaceLabels(t, p)
	if len(before) == 0 {
		t.Fatal("the default strip previews no labels")
	}
	set(t, k, p, "modules.workspaces.workspace-map", map[string]any{"1": map[string]any{"label": "one"}})
	if got := previewedWorkspaceLabels(t, p); len(got) != len(before) || got[0] != "one" {
		t.Errorf("a workspace-map label for 1 previews %v, want one first", got)
	}
	set(t, k, p, "modules.workspaces.display-mode", "none")
	if got := previewedWorkspaceLabels(t, p); len(got) != 0 {
		t.Errorf("display-mode none previews labels %v", got)
	}
}

func TestARefusedWorkspacesValueLeavesThePreviewAsItWas(t *testing.T) {
	k := testKit(t, "")
	p := buildPage(k, workspacesPage(compositor.Unknown))
	before := previewedWorkspaceLabels(t, p)
	if err := k.store.set("modules.workspaces.display-mode", "sideways"); err == nil {
		t.Fatal("display-mode sideways was accepted")
	}
	p.refresh()
	if got := previewedWorkspaceLabels(t, p); !slices.Equal(got, before) {
		t.Errorf("a refused display-mode previews %v, want %v as before", got, before)
	}
}

func TestTheBarPagePreviewsTheWorkspaceStrip(t *testing.T) {
	k := testKit(t, "bar:\n  layout:\n    - monitor: \"*\"\n      show: true\n      left: [workspaces]\n")
	p := buildPage(k, barPage(nil))
	if got := previewedWorkspaceLabels(t, p); len(got) == 0 {
		t.Error("the bar previews a workspace strip without labels")
	}
	for _, w := range treetest.WithClass(previewedBar(t, p), "workspaces") {
		if _, ok := w.(*widget.SegmentIndicator); !ok || len(treetest.All[*barview.Button](w)) != 0 {
			t.Errorf("the workspaces module previews as %T, want the strip alone", w)
		}
	}
}

// A bar item's preview strip stood 8px in from the column on each side,
// the floating bar's insets from a screen's edges kept on a strip that
// stands on no screen. The strip paints from edge to edge of the column
// the cards under it span.
func TestABarItemPreviewSpansTheColumnOfTheCardsUnderIt(t *testing.T) {
	for _, id := range []string{"cpu", "keyboard-input"} {
		win := laidOutPage(t, "", id, sweepW)
		bars := treetest.All[*widget.Bar](partsIn[*livePreview](win.page)[0].widget())
		cards := treetest.WithClass(win.page, css.Card)
		if len(bars) != 1 || len(cards) == 0 {
			t.Fatalf("%s: %d previewed bars and %d cards", id, len(bars), len(cards))
		}
		bar, card := bars[0].Bounds(), cards[0].(widget.Boundser).Bounds()
		if bar.X != card.X || bar.W != card.W {
			t.Fatalf("%s: the preview strip is laid out over x %d..%d, the cards over %d..%d", id, bar.X, bar.X+bar.W, card.X, card.X+card.W)
		}
		window, y := render.Rect{W: sweepW, H: windowHeight}, bar.Y+bar.H/2
		page := paintedAt(win.root, window, bar.X-2, y)
		for _, x := range []int{bar.X, bar.X + bar.W - 1} {
			if got := paintedAt(win.root, window, x, y); got == page {
				t.Errorf("%s: the preview strip leaves x=%d the page's color, inset from the cards' edge", id, x)
			}
		}
	}
}

// A bar item's preview paints its Icon Background behind the icon under
// the button variants that draw one, as lys-shell's bar does, and none
// under the basic variant, which draws no icon background.
func TestABarItemPreviewPaintsItsIconBackgroundWhereTheVariantDrawsOne(t *testing.T) {
	iconBg := func(variant string) render.Color {
		win := laidOutPage(t, "bar:\n  button-variant: "+variant+"\nmodules:\n  background-apps:\n    icon-bg-color: red\n", "background-apps", 1000)
		icons := treetest.WithClass(previewedButton(t, previewedBar(t, win.page), "background-apps"), "bar-button-icon")
		if len(icons) != 1 {
			t.Fatalf("%s: %d button icons", variant, len(icons))
		}
		return widget.StyleBackground(icons[0])
	}
	if c := iconBg("block-prefix"); c.A() == 0 {
		t.Error("under block-prefix the icon background is not painted")
	}
	if c := iconBg("basic"); c.A() != 0 {
		t.Errorf("under basic the icon is painted %v behind", c)
	}
}

// The bar preview's fitWidth styles once under the page: its scale is
// drawn, not an inline declaration set in Arrange after its first style
// (#577). A class added afterwards still restyles it, so the count is
// the work, not a blanket zero.
func TestTheBarPreviewFitWidthStylesOnce(t *testing.T) {
	win := laidOutPage(t, "", barPageID, windowWidth)
	fits := treetest.All[*fitWidth](win.page)
	if len(fits) == 0 {
		t.Fatal("the bar page shows no fitted preview")
	}
	for i, f := range fits {
		if got := ownRestyles(f); got != 1 {
			t.Errorf("fitWidth %d styled its box %d times, want once", i, got)
		}
		if got := widget.RestyledAgainCount(f); got != 0 {
			t.Errorf("fitWidth %d styled again %d times, want none", i, got)
		}
		before := ownRestyles(f)
		f.AddClass("settings-fit-changed")
		f.Box.Measure(widget.Row, widget.Unknown)
		if got := ownRestyles(f); got <= before {
			t.Errorf("a class added to fitWidth %d styled its box %d times, want past %d", i, got, before)
		}
	}
}

// The fitWidth draws a child wider than its slot scaled down about the
// slot's top left corner, and a child that fits at its natural size.
func TestTheFitWidthPaintsAWideChildScaledDownAndANarrowOneWhole(t *testing.T) {
	withTheme(t, widget.DarkTheme())
	red := render.RGB(200, 40, 40)
	draw := func(w, h int) *fitWidth {
		child := widget.NewDrawingArea(w, h)
		child.OnDraw = func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, red) }
		return newFitWidth(child)
	}
	const wide, tall = 120, 30
	paint := func(f *fitWidth, r render.Rect) []byte {
		stride := render.Stride(wide)
		data := make([]byte, stride*tall)
		f.Arrange(r)
		f.Paint(render.New(data, stride, wide, tall))
		return data
	}
	pixel := func(data []byte, x, y int) render.Color {
		i := y*render.Stride(wide) + 4*x
		return render.ColorFromBytes(data[i : i+4])
	}
	f := draw(100, 20)
	data := paint(f, render.Rect{X: 0, Y: 0, W: 50, H: f.Measure(widget.Column, 50).Nat})
	if got := pixel(data, 25, 5); got != red {
		t.Errorf("the scaled child paints %08x at (25, 5), want %08x", uint32(got), uint32(red))
	}
	for _, at := range [][2]int{{75, 5}, {25, 15}} {
		if got := pixel(data, at[0], at[1]); got != 0 {
			t.Errorf("the scaled child paints %08x at %v, past its fitted size", uint32(got), at)
		}
	}
	narrow := draw(100, 20)
	data = paint(narrow, render.Rect{X: 0, Y: 0, W: 120, H: narrow.Measure(widget.Column, 120).Nat})
	if got := pixel(data, 75, 15); got != red {
		t.Errorf("a child that fits paints %08x at (75, 15), want %08x", uint32(got), uint32(red))
	}
}
