package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const tintBarW, tintBarH = 1000, 100

// tintBar is a styled bar of one tray item at the start and a clock in
// the center, and the tray item's entry.
func tintBar(t *testing.T, ctx ModuleContext) (*widget.Bar, *trayEntry) {
	t.Helper()
	item := &sni.Item{Bus: ":1.1", Path: "/a", ID: "slack", IconName: "slack"}
	store := sni.NewStore()
	store.Put(item)
	ctx.SNI, ctx.Tray = store, &fakeTray{}
	ctx.Attachers = &[]interface{ Attach(app.Host) }{}
	layout := config.BarLayout{Monitor: "*", Left: []config.BarItem{{Module: config.ModuleSystray}}, Center: []config.BarItem{{Module: config.ModuleClock}}}
	bar := buildRootOnHeadlessLoop(ctx, layout, "DP-1")
	settleBar(bar, widget.Size{W: tintBarW, H: tintBarH})
	for _, a := range *ctx.Attachers {
		if m, ok := a.(*systrayModule); ok {
			if e, ok := m.entries[item.Key()]; ok {
				return bar, e
			}
		}
	}
	t.Fatal("the bar holds no tray entry")
	return nil, nil
}

// settleRoot lays root out at a roomy box so its styles resolve.
func settleRoot(root widget.Widget) {
	size := widget.SizeWithin(root, widget.Size{W: tintBarW, H: tintBarH})
	root.Arrange(render.Rect{W: size.W, H: size.H})
}

// tintLimit is the most a hover or a press may close of what a bar
// pixel leaves see-through: a quarter, so the wallpaper still shows.
func tintLimit(bar render.Color) int { return (255 - int(bar.A())) / 4 }

// A hovered tray item tints the translucent bar under it: the bar and
// the wallpaper behind it still show through, and the tint covers the
// item's box and nothing beside it. An item whose menu is open tints
// deeper, still translucent; an item the pointer left paints no fill
// again.
func TestATrayItemTintsTheTranslucentBar(t *testing.T) {
	cfg := config.Defaults()
	if cfg.Bar.BackgroundOpacity >= 100 {
		t.Fatalf("background-opacity %d, want the default bar translucent", cfg.Bar.BackgroundOpacity)
	}
	ctx := styledContext(t, cfg)
	bar, e := tintBar(t, ctx)
	box := e.button.Bounds()
	inside := widget.Point{X: box.X + box.W/2, Y: box.Y}
	beside := widget.Point{X: box.X - 1, Y: box.Y + box.H/2}
	above := widget.Point{X: box.X + box.W/2, Y: box.Y - 1}
	if beside.X < 0 || above.Y < 0 {
		t.Fatalf("tray item %+v touches the bar's edge", box)
	}
	paint := func(p widget.Point) render.Color { return paintedAt(bar, tintBarW, tintBarH, p) }

	rest, restBeside, restAbove := paint(inside), paint(beside), paint(above)
	if rest.A() == 0 || rest.A() == 0xff {
		t.Fatalf("the bar under the tray item = %#08x, want translucent", uint32(rest))
	}
	if bg := widget.StyleBackground(e.button); bg.A() != 0 {
		t.Errorf("the resting tray item fills %#08x, want no fill", uint32(bg))
	}

	router, _ := treetest.Pointer(bar, e.button, tintBarW, tintBarH)
	hovered := paint(inside)
	if hovered == rest {
		t.Fatalf("the hovered tray item paints %#08x, as at rest", uint32(rest))
	}
	if hovered.A() == 0xff {
		t.Errorf("the hovered tray item paints %#08x, opaque over the translucent bar", uint32(hovered))
	}
	hoverStep := int(hovered.A()) - int(rest.A())
	if hoverStep > tintLimit(rest) {
		t.Errorf("hovering raises the bar's alpha from %d to %d, more than the %d a tint may", rest.A(), hovered.A(), tintLimit(rest))
	}
	if got := e.button.Bounds(); got != box {
		t.Errorf("hovering moved the tray item from %+v to %+v", box, got)
	}
	if got := paint(beside); got != restBeside {
		t.Errorf("beside the hovered tray item the bar paints %#08x, want its rest %#08x", uint32(got), uint32(restBeside))
	}
	if got := paint(above); got != restAbove {
		t.Errorf("above the hovered tray item the bar paints %#08x, want its rest %#08x", uint32(got), uint32(restAbove))
	}

	// A bar button takes no deeper fill under a press: its open dropdown
	// is what marks it, as the tray entry's open menu marks the entry.
	onHeadlessLoop(ctx.loop, func() bool { e.button.SetPressed(true); return true })
	pressed := paint(inside)
	onHeadlessLoop(ctx.loop, func() bool { e.button.SetPressed(false); return true })
	if pressed != hovered {
		t.Errorf("the pressed tray item paints %#08x, want the hovered one's %#08x", uint32(pressed), uint32(hovered))
	}

	router.Move(widget.Point{X: tintBarW - 1, Y: tintBarH - 1})
	if left := paint(inside); left != rest {
		t.Errorf("after the pointer left the tray item paints %#08x, want the bar's %#08x", uint32(left), uint32(rest))
	}
	release := onHeadlessLoop(ctx.loop, func() func() { return e.button.HoldOpen(barview.LabelFollows) })
	open := paint(inside)
	openStep := int(open.A()) - int(rest.A())
	if openStep <= hoverStep {
		t.Errorf("the open tray item raises the bar's alpha by %d, no more than hovering's %d", openStep, hoverStep)
	}
	if openStep > tintLimit(rest) || open.A() == 0xff {
		t.Errorf("the open tray item paints %#08x over the bar's %#08x, more than a tint", uint32(open), uint32(rest))
	}
	onHeadlessLoop(ctx.loop, func() bool { release(); return true })
	if back := paint(inside); back != rest {
		t.Errorf("the closed menu leaves the entry painting %#08x, want the bar's %#08x", uint32(back), uint32(rest))
	}
}

// The tray items, the task entries, the dock entries and the basic
// module buttons take their hover and pressed fills from one place,
// the stylesheet, which no programmatic color outranks.
func TestBarItemsShareOneHoverAndPressedTint(t *testing.T) {
	cfg := config.Defaults()
	if cfg.Bar.ButtonVariant != config.ButtonBasic {
		t.Fatalf("button-variant %s, want the basic buttons the tint applies to", cfg.Bar.ButtonVariant)
	}
	cfg.Dock.Pinned = []string{"a"}
	ctx := styledContext(t, cfg)
	bar, tray := tintBar(t, ctx)
	module := clockButton(bar)

	task := newTaskButton(ctx, 24, "task-item")
	taskRoot := widget.NewBox(widget.Row, 0, 0)
	widget.SetStyleRoot(taskRoot)
	ctx.Theme.Attach(taskRoot)
	taskRoot.Append(task, false)
	settleRoot(taskRoot)

	rig := newDockRigIn(t, ctx, cfg.Dock)
	dockRoot := widget.NewBox(widget.Row, 0, 0)
	widget.SetStyleRoot(dockRoot)
	ctx.Theme.Attach(dockRoot)
	dockRoot.Append(rig.d.surface, true)
	settleRoot(dockRoot)
	hostStill(t, ctx, dockRoot)
	entry, ok := rig.d.entries["a"]
	if !ok {
		t.Fatal("the dock shows no entry for the pinned app")
	}

	buttons := map[string]*widget.Button{"task entry": task.Button, "dock entry": entry.Button}
	for name, b := range buttons {
		if b.BgHover != 0 || b.BgPressed != 0 {
			t.Errorf("the %s carries programmatic fills %#08x and %#08x over the stylesheet's", name, uint32(b.BgHover), uint32(b.BgPressed))
		}
	}
	if tray.button.BgHover != 0 || tray.button.BgPressed != 0 {
		t.Errorf("the tray item carries programmatic fills %#08x and %#08x over the stylesheet's", uint32(tray.button.BgHover), uint32(tray.button.BgPressed))
	}

	hover := onHeadlessLoop(ctx.loop, func() render.Color {
		module.SetHovered(true)
		defer module.SetHovered(false)
		return widget.StyleBackground(module)
	})
	if hover.A() == 0 || hover.A() >= 0x80 {
		t.Fatalf("the hovered module button fills %#08x, want a translucent tint", uint32(hover))
	}
	pressed := onHeadlessLoop(ctx.loop, func() render.Color {
		release := module.HoldOpen(barview.LabelFollows)
		defer release()
		return widget.StyleBackground(module)
	})
	if pressed.A() <= hover.A() || pressed.A() >= 0x80 {
		t.Fatalf("the open module button fills %#08x, want a translucent tint deeper than the hover's %#08x", uint32(pressed), uint32(hover))
	}

	for name, b := range buttons {
		fills := onHeadlessLoop(ctx.loop, func() [3]render.Color {
			var out [3]render.Color
			out[0] = widget.StyleBackground(b)
			b.SetHovered(true)
			out[1] = widget.StyleBackground(b)
			b.SetPressed(true)
			out[2] = widget.StyleBackground(b)
			b.SetPressed(false)
			b.SetHovered(false)
			return out
		})
		rest, hovered, held := fills[0], fills[1], fills[2]
		if rest.A() != 0 {
			t.Errorf("the resting %s fills %#08x, want no fill", name, uint32(rest))
		}
		if hovered != hover {
			t.Errorf("the hovered %s fills %#08x, want the module buttons' %#08x", name, uint32(hovered), uint32(hover))
		}
		if held != pressed {
			t.Errorf("the pressed %s fills %#08x, want the module buttons' %#08x", name, uint32(held), uint32(pressed))
		}
	}

	// The tray entry is a bar button too: the pointer fills it as it
	// fills the module buttons, a press adds nothing, and the open menu
	// marks it as an open dropdown marks its button.
	entryFills := onHeadlessLoop(ctx.loop, func() [3]render.Color {
		var out [3]render.Color
		tray.button.SetHovered(true)
		out[0] = widget.StyleBackground(tray.button)
		tray.button.SetPressed(true)
		out[1] = widget.StyleBackground(tray.button)
		tray.button.SetPressed(false)
		tray.button.SetHovered(false)
		release := tray.button.HoldOpen(barview.LabelFollows)
		out[2] = widget.StyleBackground(tray.button)
		release()
		return out
	})
	if entryFills[0] != hover {
		t.Errorf("the hovered tray item fills %#08x, want the module buttons' %#08x", uint32(entryFills[0]), uint32(hover))
	}
	if entryFills[1] != hover {
		t.Errorf("the pressed tray item fills %#08x, want the hover fill %#08x", uint32(entryFills[1]), uint32(hover))
	}
	if entryFills[2] != pressed {
		t.Errorf("the tray item whose menu is open fills %#08x, want the open module buttons' %#08x", uint32(entryFills[2]), uint32(pressed))
	}
}

// A theme change restyles the open bar in place: a tray icon tinted by
// name shows the new palette at once, with no tick of the tray, and an
// icon in its own colors keeps them.
func TestARestyledBarTintsItsTrayIconsInTheNewPalette(t *testing.T) {
	const red = render.Color(0xff123456)
	for _, tc := range []struct {
		name      string
		overrides []config.TrayItemOverride
		want      render.Color
	}{
		{"an override's color", []config.TrayItemOverride{{Name: "slack", Color: new(config.TokenStatusError.Color())}}, red},
		{"no override", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.Systray.Overrides = tc.overrides
			ctx := styledContext(t, cfg)
			bar, e := tintBar(t, ctx)
			widget.CollectDamage(bar)
			ctx.Style.palette.Red = red
			barview.Restyle(bar, cfg)
			if got := e.icon.(*widget.Icon).Tint(); got != tc.want {
				t.Errorf("the restyled icon is tinted %#08x, want %#08x", uint32(got), uint32(tc.want))
			}
			rects := settledDamage(bar)
			if repaints := len(rects) > 0; repaints != (tc.want != 0) {
				t.Errorf("the restyled bar repaints %v, want the tinted icon alone", rects)
			}
			for _, r := range rects {
				if in := r.Intersect(e.button.Bounds()); in != r {
					t.Errorf("the restyled bar repaints %v, outside the tray item's %v", r, e.button.Bounds())
				}
			}
		})
	}
}

// settledDamage lays bar out and takes what its next frame repaints.
func settledDamage(bar *widget.Bar) []render.Rect {
	settleBar(bar, widget.Size{W: tintBarW, H: tintBarH})
	rects, _ := widget.CollectDamage(bar)
	return rects
}

// The spectrum follows a theme change at once too, with no frame of
// sound; one in a color of its own is not painted again.
func TestARestyledBarPaintsItsSpectrumInTheNewPalette(t *testing.T) {
	const red = render.Color(0xff123456)
	for _, tc := range []struct {
		name    string
		color   config.ColorValue
		follows bool
	}{
		{"a palette color", config.TokenStatusError.Color(), true},
		{"a color of its own", config.ColorValue{Kind: config.ColorCustom, Hex: "#a6e3a1"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.Cava.Color = tc.color
			ctx := styledContext(t, cfg)
			layout := config.BarLayout{Monitor: "*", Center: []config.BarItem{{Module: config.ModuleCava}}}
			bar := buildRootOnHeadlessLoop(ctx, layout, "DP-1")
			settledDamage(bar)
			ctx.Style.palette.Red = red
			barview.Restyle(bar, cfg)
			if repaints := len(settledDamage(bar)) > 0; repaints != tc.follows {
				t.Errorf("the restyled bar repaints: %v, want %v", repaints, tc.follows)
			}
			size := settleBar(bar, widget.Size{W: tintBarW, H: tintBarH})
			data := make([]byte, render.Stride(size.W)*size.H)
			bar.Paint(render.New(data, render.Stride(size.W), size.W, size.H))
			if shows := countColor(data, func(c render.Color) bool { return c == red }) > 0; shows != tc.follows {
				t.Errorf("the restyled spectrum shows the new red: %v, want %v", shows, tc.follows)
			}
		})
	}
}
