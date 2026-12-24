package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// trayOnBar builds a bar holding a clock and the tray, whose four items
// draw every kind of glyph: a themed name, a pixmap, a badge over a
// name, and the fallback.
func trayOnBar(t *testing.T, ctx ModuleContext) (*widget.Bar, *systrayModule) {
	t.Helper()
	store := sni.NewStore()
	store.Put(&sni.Item{Bus: ":1.1", Path: "/a", ID: "named", IconName: "steam"})
	store.Put(&sni.Item{Bus: ":1.2", Path: "/b", ID: "pixmap", IconPixmap: []sni.Pixmap{solidPixmap(1, 0xff00ff00)}})
	store.Put(&sni.Item{Bus: ":1.3", Path: "/c", ID: "badge", IconName: "steam", OverlayIconName: "badge"})
	store.Put(&sni.Item{Bus: ":1.4", Path: "/d", ID: "bare"})
	ctx.SNI, ctx.Tray = store, &fakeTray{}
	ctx.Attachers = &[]interface{ Attach(app.Host) }{}
	layout := config.BarLayout{Monitor: "*", Left: []config.BarItem{{Module: config.ModuleClock}, {Module: config.ModuleSystray}}}
	bar := buildRootOnHeadlessLoop(ctx, layout, "DP-1")
	settleBar(bar, widget.Size{W: 1600, H: 40})
	for _, a := range *ctx.Attachers {
		if m, ok := a.(*systrayModule); ok {
			return bar, m
		}
	}
	t.Fatal("the bar holds no tray")
	return nil, nil
}

// entryRects are the tray entry buttons' bounds, in the row's order.
func entryRects(m *systrayModule) []render.Rect {
	out := make([]render.Rect, len(m.order))
	for i, e := range m.order {
		out[i] = e.button.Bounds()
	}
	return out
}

// The tray's entries present as the bar's status icons do: each is one
// button of the same width at rest whatever its glyph, the icons alone,
// spaced by the module spacing rather than a gap of the tray's own; the
// pointer over one grows nothing.
func TestTrayEntriesShareOneWidthAndTheModuleSpacing(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.ModuleSpacing = config.Px(7)
	cfg.Systray.ItemGap = config.Px(31)
	bar, m := trayOnBar(t, styledContext(t, cfg))
	if len(m.order) != 4 {
		t.Fatalf("the tray holds %d entries, want its four items", len(m.order))
	}
	if got := m.root.Spacing(); got != 7 {
		t.Errorf("the tray spaces its entries %dpx apart, want the 7px module spacing", got)
	}
	rest := entryRects(m)
	for i := 1; i < len(rest); i++ {
		if gap := rest[i].X - (rest[i-1].X + rest[i-1].W); gap != 7 {
			t.Errorf("entries %d and %d sit %dpx apart, want 7px", i-1, i, gap)
		}
	}
	for _, e := range m.order {
		if w := e.button.Bounds().W; w != rest[0].W {
			t.Errorf("%s is %dpx wide beside %dpx, want one width per entry at rest", e.item.ID, w, rest[0].W)
		}
		if !e.button.HasClass(barview.IconOnlyClass) || e.button.LabelShown() || e.button.Label().Text() != "" {
			t.Errorf("%s shows %q labelled %v, want its icon alone", e.item.ID, e.button.Label().Text(), e.button.LabelShown())
		}
	}

	// The pointer on an entry grows nothing: an entry has no label to
	// grow out, so the row holds still under it.
	router, _ := treetest.Pointer(bar, m.order[0].button, 1600, 40)
	router.Move(widget.Point{X: rest[0].X + rest[0].W/2, Y: rest[0].Y + rest[0].H/2})
	settleBar(bar, widget.Size{W: 1600, H: 40})
	if after := entryRects(m); !slices.Equal(after, rest) {
		t.Errorf("hovering the first entry moved the row from %v to %v, want it still", rest, after)
	}
}

// The entry whose menu is open carries the button state a module's open
// dropdown does, and gives it back when the menu closes.
func TestATrayEntryHoldsItsButtonWhileItsMenuIsOpen(t *testing.T) {
	cfg := config.Defaults()
	it := &sni.Item{Bus: ":1.1", Path: "/a", ID: "app", IconName: "app"}
	m, tray, _ := newTrayForTest(t, cfg, it)
	tray.setMenu(sni.MenuItem{Children: []sni.MenuItem{{ID: 1, Label: "Open", Visible: true, Enabled: true}}})
	key := it.Key()
	if _, ok := m.entries[key]; !ok {
		t.Fatal("the tray holds no entry for the item")
	}
	openTrayMenu(t, m, key)
	if !onHeadlessLoop(m.ctx.loop, func() bool { return m.entries[key].button.HasState(widget.StateChecked) }) {
		t.Error("the open menu left its entry unmarked, want the held button state")
	}
	onHeadlessLoop(m.ctx.loop, func() bool { m.closeMenu(); return true })
	if onHeadlessLoop(m.ctx.loop, func() bool { return m.entries[key].button.HasState(widget.StateChecked) }) {
		t.Error("the closed menu kept its entry marked")
	}
}
