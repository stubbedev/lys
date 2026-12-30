package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestUpdatesIsAnUnknownBarModule(t *testing.T) {
	var module BarModule
	err := module.UnmarshalConfig("updates")
	if err == nil || !strings.HasPrefix(err.Error(), "unknown variant `updates`, expected one of `agents`, `audio`") {
		t.Fatalf("updates = %v, want the unknown-variant error", err)
	}
	if _, removed := errors.AsType[*RemovedModuleError](err); removed {
		t.Errorf("updates = %v, want an unknown module, not a removed one", err)
	}
	if strings.Contains(err.Error(), "`updates`, `") || strings.Contains(err.Error(), ", `updates`") {
		t.Errorf("updates = %v, which still offers updates", err)
	}
	if err := module.UnmarshalConfig("weather"); err != nil || module != ModuleWeather {
		t.Errorf("weather = %q, %v, want the weather module", module, err)
	}
}

func TestUpdatesInABarLayoutIsRefused(t *testing.T) {
	for shape, left := range map[string]string{
		"plain":   "updates",
		"classed": "{module: updates, class: x}",
		"grouped": "{name: g, modules: [clock, updates]}",
	} {
		cfg, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - left: [clock, "+left+"]\n"))
		diags := diagnosticsTitled(err, "invalid config value")
		if len(diags) != 1 || diags[0].Field("Error") != "data did not match any variant of untagged enum BarItem" {
			t.Errorf("%s: diagnostics %+v from %v, want the untagged-enum BarItem error", shape, diags, err)
		}
		if len(cfg.Bar.Layout) != 1 || !slices.Equal(cfg.Bar.Layout[0].Left, DefaultBarLayout().Left) {
			t.Errorf("%s: a refused layout = %+v, want the default", shape, cfg.Bar.Layout)
		}
	}
	if _, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - left: [clock, weather]\n")); err != nil {
		t.Errorf("a layout without updates = %v", err)
	}
}

// The status modules are the ones the bar shows as status icons: their
// icons alone at rest, a value on hover and a dropdown on click. The
// tray, the clock and the other modules are not among them.
func TestTheStatusModulesAreTheBarsStatusIcons(t *testing.T) {
	want := []BarModule{ModuleBrightness, ModuleBattery, ModuleAudio, ModuleMicrophone, ModuleBluetooth, ModuleNetwork, ModuleNotifications}
	if !slices.Equal(StatusModules, want) {
		t.Errorf("the status modules are %v, want %v", StatusModules, want)
	}
	for _, m := range want {
		if !m.IsStatus() {
			t.Errorf("%s is no status module, want one", m)
		}
	}
	for _, m := range []BarModule{ModuleClock, ModuleSystray, ModulePower, ModuleBackgroundApps, ModuleSeparator, CustomModule("gpu")} {
		if m.IsStatus() {
			t.Errorf("%s is a status module, want none", m)
		}
	}
}

// The default layout states its status group: the status modules it
// shows right sit in one group named status, and none of them outside it.
func TestTheDefaultLayoutNamesItsStatusGroup(t *testing.T) {
	right := DefaultBarLayout().Right
	var groups []*BarGroup
	at := -1
	for i, item := range right {
		if item.IsGroup() {
			groups = append(groups, item.Group)
			at = i
			continue
		}
		if item.Module.IsStatus() {
			t.Errorf("the default layout lists %s outside the status group", item.Module)
		}
	}
	if len(groups) != 1 || groups[0].Name != StatusGroupName {
		t.Fatalf("the default right section holds the groups %+v, want the one status group", groups)
	}
	for _, m := range groups[0].Modules {
		if !m.Module.IsStatus() {
			t.Errorf("the default status group holds %s, which is no status module", m.Module)
		}
	}
	if DefaultBarLayout().Right[at].Group == groups[0] {
		t.Error("two default layouts share one status group")
	}
}

// Status modules a layout lists side by side load as the separate items
// it lists: no group forms of them.
func TestAdjacentStatusModulesLoadAsTheItemsTheLayoutLists(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - right: [battery, network, audio]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []BarItem{{Module: ModuleBattery}, {Module: ModuleNetwork}, {Module: ModuleAudio}}
	if got := cfg.Bar.Layout[0].Right; !slices.Equal(got, want) {
		t.Errorf("right = %+v, want %+v", got, want)
	}
}
