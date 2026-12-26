package bar

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/ui/widget"
)

// stubModule is a module that is nothing but its root.
type stubModule struct{ root *widget.Box }

func (m stubModule) Root() widget.Widget { return m.root }

// buttonModule is a stub module that is a bar button.
type buttonModule struct{ btn *barButton }

func (m buttonModule) Root() widget.Widget { return m.btn }

func (m buttonModule) button() *barButton { return m.btn }

// An unavailable module is left out of its row and the rest of the
// section still builds: one missing daemon never takes the bar down.
func TestAppendItemsSkipsModuleThatFailsToBuild(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ok := buttonModule{btn: newBarButtonAround(ctx, widget.NewBox(widget.Row, 0, 0))}
	ctx.factories = map[config.BarModule]Factory{
		"test-ok": func(ModuleContext) (Module, error) { return ok, nil },
		"test-missing": func(ModuleContext) (Module, error) {
			return nil, errors.New("bluetooth: The name is not activatable")
		},
	}

	row := itemsZone([]config.BarItem{{Module: "test-missing"}, {Module: "test-ok"}}, ctx)

	items := row.Children()
	if len(items) != 2 {
		t.Fatalf("section items = %d, want 2 (one bar-item per layout item)", len(items))
	}
	if got := len(items[0].(*widget.Box).Children()); got != 0 {
		t.Fatalf("failed module's bar-item children = %d, want 0 (the module is left out)", got)
	}
	if got := len(items[1].(*widget.Box).Children()); got != 1 {
		t.Fatalf("working module's bar-item children = %d, want 1", got)
	}
}

// An unknown module name is logged and skipped the same way, instead
// of failing the whole bar.
func TestAppendItemsSkipsUnknownModule(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	row := itemsZone([]config.BarItem{{Module: "no-such-module"}}, ctx)
	if got := len(row.Children()[0].(*widget.Box).Children()); got != 0 {
		t.Fatalf("unknown module's bar-item children = %d, want 0", got)
	}
}

// Every module the config accepts has a factory, so no layout entry
// the config takes is dropped as unknown.
func TestEveryBuiltinModuleHasAFactory(t *testing.T) {
	for _, m := range config.BuiltinModules {
		if _, ok := builtinFactories()[m]; !ok {
			t.Errorf("%s is accepted by the config but has no factory", m)
		}
	}
	ctx := newTestContext(t, config.Defaults())
	if _, err := createOnHeadlessLoop("updates", ctx); err == nil || err.Error() != `bar: unknown module "updates"` {
		t.Errorf("updates: %v, want the unknown-module error", err)
	}
}

// Modules that show an icon carry it: the clock assembles its
// icon-name beside the time, and a bare icon root (power, dashboard)
// becomes an icon-only button with the icon as its .bar-button-icon.
func TestModulesCarryTheirIcons(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	m, err := createOnHeadlessLoop(config.ModuleClock, ctx)
	if err != nil {
		t.Fatal(err)
	}
	btn, ok := m.Root().(*barButton)
	if !ok || shownIcon(btn) == nil || shownIcon(btn).Name() != cfg.Clock.IconName || btn.Label().Text() == "" {
		t.Fatalf("clock root %T, want a bar button with %q and the time", m.Root(), cfg.Clock.IconName)
	}
	cfg.Clock.IconShow = false
	if m, err = createOnHeadlessLoop(config.ModuleClock, ctx); err != nil {
		t.Fatal(err)
	}
	if btn := m.Root().(*barButton); shownIcon(btn) != nil {
		t.Error("icon-show off kept the clock icon")
	}

	if m, err = createOnHeadlessLoop(config.ModulePower, ctx); err != nil {
		t.Fatal(err)
	}
	b, ok := m.Root().(*barButton)
	if !ok {
		t.Fatalf("power root %T, want a bar button", m.Root())
	}
	icon := shownIcon(b)
	if icon == nil || icon.Name() != cfg.Power.IconName || !icon.HasClass("bar-button-icon") || b.Label().Visible() {
		t.Errorf("power: icon shown %v, label visible %v, want the button's own icon.bar-button-icon and no label", icon != nil, b.Label().Visible())
	}
}

// itemsZone is a bar zone holding items.
func itemsZone(items []config.BarItem, ctx ModuleContext) *widget.Box {
	return onHeadlessLoop(ctx.loop, func() *widget.Box {
		zone := widget.NewBox(widget.Row, 0, 0)
		appendItems(zone, items, ctx)
		return zone
	})
}

func TestAModuleThatIsNoButtonAndOwnsNoChromeIsRefused(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	row := widget.NewBox(widget.Row, 0, 0)
	err := mountModule(row, config.BarItem{Module: "plain"}, stubModule{root: widget.NewBox(widget.Row, 0, 0)}, ctx)
	if err == nil || err.Error() != `bar: module "plain" is neither a bar button nor has chrome of its own` {
		t.Errorf("a plain box root mounted with %v, want it refused", err)
	}
	if len(row.Children()) != 0 {
		t.Errorf("the refused module left %d widgets in the row", len(row.Children()))
	}
}

func TestAClickOnADropdownThatDoesNotOpenIsLogged(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Dropdowns = newDropdownRegistry(nil, ctx, ctx.Style)
	btn := newBarButtonAround(ctx, widget.NewBox(widget.Row, 0, 0))
	if err := mountModule(widget.NewBox(widget.Row, 0, 0), config.BarItem{Module: "clicked"}, buttonModule{btn: btn}, ctx); err != nil {
		t.Fatal(err)
	}
	logged := logtest.Capture(t)
	btn.run(config.ClickAction{}, inputPress)
	if got := logged.String(); got != "" {
		t.Errorf("a click bound to nothing logged %q", got)
	}
	btn.run(config.OpenDropdown(config.DropdownBattery), inputPress)
	if got := logged.String(); !strings.Contains(got, `bar: clicked: dropdown "battery": `) {
		t.Errorf("logged %q, want the module and the dropdown that did not open", got)
	}
}

// Every built-in module that builds is either a bar button or has
// chrome of its own, never both and never neither.
func TestEveryBuiltModuleIsAButtonOrOwnsItsChrome(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	built := 0
	for _, name := range slices.Sorted(maps.Keys(builtinFactories())) {
		m, ok := createWithoutServices(ctx, name)
		if !ok {
			continue
		}
		built++
		_, chrome := m.(interface{ ownsChrome() })
		b, button := m.(interface{ button() *barButton })
		switch {
		case chrome == button:
			t.Errorf("%s: owns chrome %v, is a button %v; want exactly one", name, chrome, button)
		case button && widget.Widget(b.button()) != m.Root():
			t.Errorf("%s: its button is not its root", name)
		}
	}
	if built < len(modulesThatNeedNoService) {
		t.Errorf("only %d modules built without their services, want at least %v", built, modulesThatNeedNoService)
	}
}

// createWithoutServices is the module name builds in ctx, false when it
// cannot build without the services ctx lacks.
func createWithoutServices(ctx ModuleContext, name config.BarModule) (m Module, ok bool) {
	defer func() {
		if recover() != nil {
			m, ok = nil, false
		}
	}()
	m, err := createOnHeadlessLoop(name, ctx)
	return m, err == nil
}
