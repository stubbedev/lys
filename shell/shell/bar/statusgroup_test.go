package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// statusGroupBar is a bar whose right section holds right, each module
// the bar's own button with a value, styled as the shell styles a bar.
func statusGroupBar(t *testing.T, cfg *config.Config, right ...config.BarItem) *widget.Bar {
	t.Helper()
	ctx := styledContext(t, cfg)
	bar := barview.NewBar(cfg, config.BarLayout{Monitor: "*", Show: true, Right: right}, "DP-1",
		func(row *widget.Box, item config.BarItem) {
			button := barview.NewButton(cfg, ctx.Font, nil, string(item.Module)+" 88%")
			row.Append(widget.NewBox(widget.Row, 0, 0).Append(button, false), false)
		})
	ctx.Theme.Attach(bar)
	return bar
}

// statusGroup is the layout item of the status group of modules.
func statusGroup(modules ...config.BarModule) config.BarItem {
	members := make([]config.BarItem, len(modules))
	for i, m := range modules {
		members[i] = config.BarItem{Module: m}
	}
	return config.BarItem{Group: &config.BarGroup{Name: config.StatusGroupName, Modules: members}}
}

// statusGroupBox is the status group box bar holds.
func statusGroupBox(t *testing.T, bar *widget.Bar) *widget.Box {
	t.Helper()
	groups := treetest.WithClass(bar, "bar-group")
	if len(groups) != 1 {
		t.Fatalf("the bar holds %d group boxes, want the status group's one", len(groups))
	}
	return groups[0].(*widget.Box)
}

// moduleBounds are the bounds of box's children, in order.
func moduleBounds(box *widget.Box) []render.Rect {
	kids := box.Children()
	out := make([]render.Rect, len(kids))
	for i, k := range kids {
		out[i] = k.(widget.Boundser).Bounds()
	}
	return out
}

// The status group's background and padding are its one box's, not each
// member's: the padding wraps the members once, the module spacing sits
// between them, and every strip of the box outside a member paints the
// group's one background. A status module on its own has no such box
// and paints none of it.
func TestTheStatusGroupIsOneBoxOfBackgroundAndPadding(t *testing.T) {
	const padding, spacing = 6, 2
	cfg := config.Defaults()
	cfg.Bar.ButtonGroupPadding = config.Px(padding)
	cfg.Bar.ModuleSpacing, cfg.Bar.GroupSpacing = config.Px(spacing), config.Px(10)
	cfg.Bar.ButtonGroupBackground, cfg.Bar.ButtonGroupOpacity = mustToken(config.TokenRed), 100
	bar := statusGroupBar(t, cfg, statusGroup(config.ModuleBattery, config.ModuleNetwork))
	data, _, _ := paintBarRoot(bar, 1000)
	box := statusGroupBox(t, bar).Bounds()
	members := moduleBounds(statusGroupBox(t, bar))
	if len(members) != 2 {
		t.Fatalf("the group holds %d members, want the battery and the network", len(members))
	}

	if got := members[0].X - box.X; got != padding {
		t.Errorf("the first member sits %dpx from the group's left, want the %dpx padding once", got, padding)
	}
	last := members[len(members)-1]
	if got := box.X + box.W - (last.X + last.W); got != padding {
		t.Errorf("the last member sits %dpx from the group's right, want the %dpx padding once", got, padding)
	}
	if got := members[0].Y - box.Y; got != padding {
		t.Errorf("the members sit %dpx below the group's top, want the %dpx padding once", got, padding)
	}
	if got := box.Y + box.H - (last.Y + last.H); got != padding {
		t.Errorf("the members sit %dpx above the group's bottom, want the %dpx padding once", got, padding)
	}
	widths := 0
	for i, m := range members {
		if m.W <= 0 || m.H <= 2*padding {
			t.Fatalf("member %d is %v, want a module inside the group's padding", i, m)
		}
		widths += m.W
		if i > 0 {
			if gap := m.X - (members[i-1].X + members[i-1].W); gap != spacing {
				t.Errorf("members %d and %d sit %dpx apart, want the %dpx module spacing", i-1, i, gap, spacing)
			}
		}
	}
	if want := widths + spacing*(len(members)-1) + 2*padding; box.W != want {
		t.Errorf("the group is %dpx wide, want the members' %dpx with the gaps and one padding: %dpx", box.W, widths, want)
	}

	middle := members[0].Y + members[0].H/2
	left := pixelAt(data, 1000, box.X+padding/2, middle)
	for name, px := range map[string]render.Color{
		"between the members": pixelAt(data, 1000, members[0].X+members[0].W+spacing/2, middle),
		"above them":          pixelAt(data, 1000, members[0].X+members[0].W/2, box.Y+padding/2),
		"right of them":       pixelAt(data, 1000, box.X+box.W-padding/2, middle),
	} {
		if px != left {
			t.Errorf("the group paints %#08x %s and %#08x in its left padding, want its one background", uint32(px), name, uint32(left))
		}
	}
	if outside := pixelAt(data, 1000, box.X-spacing, middle); outside == left {
		t.Errorf("the bar's background beside the group paints %#08x, the group's own", uint32(outside))
	}

	alone := statusGroupBar(t, cfg, config.BarItem{Module: config.ModuleBattery})
	if groups := treetest.WithClass(alone, "bar-group"); len(groups) != 0 {
		t.Fatalf("a status module on its own sits in %d groups, want none", len(groups))
	}
	data, _, _ = paintBarRoot(alone, 1000)
	b := alone.End().Children()[0].(*widget.Box).Bounds()
	if beside := pixelAt(data, 1000, b.X-3, b.Y+b.H/2); beside == left {
		t.Errorf("a module on its own paints the group's background %#08x beside it", uint32(beside))
	}
}

// The default bar is a translucent pane whose buttons are ink on the
// glass, but its status group kept the plain bar's group background at
// full opacity, so the status icons sat on an opaque slab. The default
// group paints nothing: between its members is the bar's own background,
// as beside the group. A configured group background still paints.
func TestTheDefaultStatusGroupPaintsNoSlabOnTheGlass(t *testing.T) {
	const spacing = 4
	cfg := config.Defaults()
	cfg.Bar.ModuleSpacing, cfg.Bar.GroupSpacing = config.Px(spacing), config.Px(10)
	cfg.Bar.ButtonGroupBackground = mustToken(config.TokenRed)
	items := []config.BarItem{statusGroup(config.ModuleBattery, config.ModuleNetwork)}
	gapAndBeside := func(cfg *config.Config) (gap, beside render.Color) {
		bar := statusGroupBar(t, cfg, items...)
		data, _, _ := paintBarRoot(bar, 1000)
		box := statusGroupBox(t, bar).Bounds()
		members := moduleBounds(statusGroupBox(t, bar))
		if len(members) != 2 {
			t.Fatalf("the group holds %d members, want the battery and the network", len(members))
		}
		middle := members[0].Y + members[0].H/2
		return pixelAt(data, 1000, members[0].X+members[0].W+spacing/2, middle), pixelAt(data, 1000, box.X-spacing, middle)
	}
	if gap, beside := gapAndBeside(cfg); gap != beside {
		t.Errorf("the default status group paints %#08x between its members over the bar's %#08x beside it", uint32(gap), uint32(beside))
	}
	cfg.Bar.ButtonGroupOpacity = 100
	if gap, beside := gapAndBeside(cfg); gap == beside {
		t.Errorf("an opaque group background paints the bar's own %#08x between its members", uint32(gap))
	}
}
