package bar

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestDashboardToggleHoldsTheKeyboard(t *testing.T) {
	rig := newDashboardRig(t)
	var window *app.Window
	apptest.On(rig.a, func() error {
		w, err := rig.a.NewWindow(app.WindowConfig{Title: "Focused", AppID: "focused", Root: widget.NewBox(widget.Column, 0, 0)})
		window = w
		return err
	})
	kb := keytest.Dial(t, rig.a)
	onWindow := func() bool { return rig.a.Session().KeyboardFocus() == window.HostSurface() }
	apptest.Until(t, rig.a, "the toplevel holds the keyboard", onWindow)
	apptest.On(rig.a, func() bool {
		rig.reg.setAnchor(config.ModuleDashboard, dashboardRigOutput, rig.anchor)
		return true
	})
	toggle := func() {
		t.Helper()
		if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("", dashboardRigOutput) }); err != nil {
			t.Fatalf("toggle: %v", err)
		}
	}
	popover := func() *app.Popover {
		rig.reg.mu.Lock()
		defer rig.reg.mu.Unlock()
		return rig.reg.opened[dashboardRigOutput].pop
	}

	toggle()
	apptest.Until(t, rig.a, "the open dashboard holds the keyboard", func() bool {
		return popover() != nil && !onWindow() && rig.a.Session().KeyboardFocus() != nil
	})
	notifications := rig.reg.ctx.Notifications
	if apptest.On(rig.a, notifications.DND) {
		t.Fatal("do not disturb starts on")
	}
	kb.Tap(keytest.Return)
	if !apptest.On(rig.a, notifications.DND) {
		t.Error("Return with no key before it did not press the first enabled tile")
	}
	kb.Tap(keytest.Space)
	if apptest.On(rig.a, notifications.DND) {
		t.Error("Space did not press the same tile")
	}

	pop := popover()
	toggle()
	apptest.Until(t, rig.a, "the second toggle closes it", pop.Closed)
	apptest.Until(t, rig.a, "the keys go back to the toplevel", onWindow)

	toggle()
	apptest.Until(t, rig.a, "it opens again", func() bool { return popover() != pop && popover() != nil && !onWindow() })
	pop = popover()
	kb.Tap(keytest.Escape)
	apptest.Until(t, rig.a, "Escape closes it", pop.Closed)
	apptest.Until(t, rig.a, "the keys go back after Escape", onWindow)
}

// A click on the dashboard's button opens it without taking the keys:
// the window that held them keeps them, as it does for every dropdown
// that opens on no input.
func TestADashboardOpenedByAClickLeavesTheKeyboard(t *testing.T) {
	rig := newDashboardRig(t)
	var window *app.Window
	apptest.On(rig.a, func() error {
		w, err := rig.a.NewWindow(app.WindowConfig{Title: "Focused", AppID: "focused", Root: widget.NewBox(widget.Column, 0, 0)})
		window = w
		return err
	})
	keytest.Dial(t, rig.a)
	onWindow := func() bool { return rig.a.Session().KeyboardFocus() == window.HostSurface() }
	apptest.Until(t, rig.a, "the toplevel holds the keyboard", onWindow)
	rig.open()
	apptest.Until(t, rig.a, "the dashboard opened", func() bool {
		rig.reg.mu.Lock()
		defer rig.reg.mu.Unlock()
		return rig.reg.opened[dashboardRigOutput].pop != nil
	})
	apptest.Dispatched(t, rig.a)
	if !apptest.On(rig.a, onWindow) {
		t.Errorf("a click-opened dashboard took the keyboard to %v", apptest.On(rig.a, rig.a.Session().KeyboardFocus))
	}
}

func TestDropdownToggleChoosesTheConnector(t *testing.T) {
	rig := newDashboardRig(t)
	if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("", "") }); err == nil || !strings.Contains(err.Error(), "no dashboard module in any bar") {
		t.Errorf("no module anywhere: %v", err)
	}
	if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("DP-9", "") }); err == nil || !strings.Contains(err.Error(), "on DP-9") {
		t.Errorf("no module on the one named: %v", err)
	}
	apptest.On(rig.a, func() bool {
		rig.reg.setAnchor(config.ModuleDashboard, dashboardRigOutput, rig.anchor)
		return true
	})
	if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("DP-9", dashboardRigOutput) }); err == nil {
		t.Error("the one named has no module, yet another opened")
	}
	if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("", "ELSEWHERE") }); err != nil {
		t.Errorf("a focused output without the module should fall to the one with it: %v", err)
	}
	rig.close()
	apptest.On(rig.a, func() bool { rig.reg.detachHost(dashboardRigOutput); return true })
	if err := apptest.On(rig.a, func() error { return rig.reg.toggleDashboard("", "") }); err == nil {
		t.Error("an unplugged output's anchor survived")
	}
}

func TestDashboardModuleRegistersItsButton(t *testing.T) {
	cfg := config.Defaults()
	ctx := styledContext(t, cfg)
	full := computeStyle(cfg, colors.Default())
	ctx.Connector = "DP-1"
	ctx.Dropdowns = newDropdownRegistry(nil, ctx, &full)
	row := widget.NewBox(widget.Row, 0, 0)
	if err := mountInto(row, ctx, config.ModuleClock); err != nil {
		t.Fatal(err)
	}
	if len(ctx.Dropdowns.anchors[config.ModuleDashboard]) != 0 {
		t.Error("the clock registered as the dashboard's anchor")
	}
	if err := mountInto(row, ctx, config.ModuleDashboard); err != nil {
		t.Fatal(err)
	}
	anchor, ok := ctx.Dropdowns.anchors[config.ModuleDashboard]["DP-1"].(*barButton)
	if !ok {
		t.Fatalf("the anchor is %T, want the module's button", ctx.Dropdowns.anchors[config.ModuleDashboard]["DP-1"])
	}
	if findByClass(row, "dashboard") == nil || anchor.BarButton == nil {
		t.Error("the anchor is not the dashboard's button")
	}
}

// A bar refilled or closed takes its module buttons with it: a request
// for the network dropdown finds no anchor on its output any more,
// while another output's stays.
func TestABarsAnchorsGoWithIt(t *testing.T) {
	cfg := config.Defaults()
	ctx := styledContext(t, cfg)
	full := computeStyle(cfg, colors.Default())
	r := newDropdownRegistry(nil, ctx, &full)
	r.setAnchor(config.ModuleNetwork, "DP-1", widget.NewBox(widget.Row, 0, 0))
	r.setAnchor(config.ModuleNetwork, "DP-2", widget.NewBox(widget.Row, 0, 0))
	if connector, _, ok := r.anchor(config.ModuleNetwork, "", "DP-2"); !ok || connector != "DP-2" {
		t.Errorf("the focused output's module anchors at %q %v, want DP-2", connector, ok)
	}
	r.forgetAnchors("DP-2")
	if connector, _, ok := r.anchor(config.ModuleNetwork, "", "DP-2"); !ok || connector != "DP-1" {
		t.Errorf("with DP-2's bar gone the module anchors at %q %v, want DP-1", connector, ok)
	}
	r.forgetAnchors("DP-1")
	if connector, _, ok := r.anchor(config.ModuleNetwork, "", ""); ok {
		t.Errorf("with no bar the module still anchors at %q", connector)
	}
}
