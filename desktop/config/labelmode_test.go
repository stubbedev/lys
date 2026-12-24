package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The status modules show their icon alone at rest and their label on
// hover; every other module keeps its label-show switch, which reads as
// the mode it means.
func TestStatusModulesDefaultToTheHoverLabel(t *testing.T) {
	cfg := Defaults()
	for _, name := range []BarModule{"audio", "microphone", "battery", "bluetooth", "brightness", "network", "notifications"} {
		if b, ok := cfg.ModuleButton(name); !ok || b.Label != LabelHover {
			t.Errorf("%s label = %q %v, want hover", name, b.Label, ok)
		}
	}
	for name, want := range map[BarModule]LabelMode{"clock": LabelAlways, "screenshot": LabelNever, "power": LabelNever} {
		if b, _ := cfg.ModuleButton(name); b.Label != want {
			t.Errorf("%s label = %q, want %q", name, b.Label, want)
		}
	}
}

func TestLabelModeShows(t *testing.T) {
	for _, tc := range []struct {
		mode           LabelMode
		rest, hovering bool
	}{
		{LabelAlways, true, true},
		{LabelHover, false, true},
		{LabelNever, false, false},
		{LabelMode("sometimes"), false, false},
	} {
		if got := tc.mode.Shows(false); got != tc.rest {
			t.Errorf("%q at rest shows %v, want %v", tc.mode, got, tc.rest)
		}
		if got := tc.mode.Shows(true); got != tc.hovering {
			t.Errorf("%q hovered shows %v, want %v", tc.mode, got, tc.hovering)
		}
	}
}

// Each mode loads; a value that is none of them is an error naming the
// key, the module keeping its default.
func TestLabelModeLoadsAndRefusesOtherValues(t *testing.T) {
	for _, mode := range []LabelMode{LabelAlways, LabelHover, LabelNever} {
		cfg, err := LoadFile(writeConfig(t, "modules:\n  battery:\n    label: "+string(mode)+"\n"))
		if err != nil || cfg.Battery.Label != mode {
			t.Errorf("label: %s loaded %q: %v", mode, cfg.Battery.Label, err)
		}
	}
	cfg, err := LoadFile(writeConfig(t, "modules:\n  battery:\n    label: sometimes\n"))
	if err == nil || !strings.Contains(err.Error(), "modules.battery.label") || !strings.Contains(err.Error(), "unknown variant `sometimes`") {
		t.Errorf("label: sometimes = %v, want an unknown variant error naming modules.battery.label", err)
	}
	if cfg.Battery.Label != LabelHover {
		t.Errorf("a bad label left %q, want the default hover", cfg.Battery.Label)
	}
}

// A status module's former label-show switch moves to its label mode, on
// to always and off to never, warning that it moved; a label already set
// wins over it, which warns too.
func TestLabelShowMovesToTheLabelMode(t *testing.T) {
	var cfg *Config
	out := logged(t, func() {
		var err error
		cfg, err = LoadFile(writeConfig(t, "modules:\n  battery:\n    label-show: false\n  network:\n    label-show: true\n  audio:\n    label-show: false\n    label: always\n  notification:\n    label-show: true\n"))
		if err != nil {
			t.Fatal(err)
		}
	})
	if cfg.Battery.Label != LabelNever || cfg.Network.Label != LabelAlways || cfg.Audio.Label != LabelAlways || cfg.Notification.Label != LabelAlways {
		t.Errorf("battery %q network %q audio %q notifications %q, want never, always, always, always",
			cfg.Battery.Label, cfg.Network.Label, cfg.Audio.Label, cfg.Notification.Label)
	}
	for _, want := range []string{
		"modules.battery.label-show moved to modules.battery.label; rename it in the config",
		"modules.network.label-show moved to modules.network.label; rename it in the config",
		"modules.notification.label-show moved to modules.notification.label; rename it in the config",
		"modules.audio.label-show is ignored: modules.audio.label is set",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "modules.bluetooth") {
		t.Errorf("an unset section warned: %s", out)
	}
}

// A module without a label mode keeps reading its label-show switch:
// nothing moves and nothing warns.
func TestLabelShowStaysOnModulesWithoutALabelMode(t *testing.T) {
	var cfg *Config
	out := logged(t, func() {
		var err error
		if cfg, err = LoadFile(writeConfig(t, "modules:\n  clock:\n    label-show: false\n")); err != nil {
			t.Fatal(err)
		}
	})
	if cfg.Clock.LabelShow || strings.Contains(out, "label-show") {
		t.Errorf("clock label-show = %v, log %q: want it read in place, silently", cfg.Clock.LabelShow, out)
	}
	if b, _ := cfg.ModuleButton("clock"); b.Label != LabelNever {
		t.Errorf("clock label = %q, want never", b.Label)
	}
}

// The former bar gaps move to the two spacings: the module gap to the
// group spacing, the group module gap to the module spacing, and the
// button gap, whose multiplier counted half a rem, to the module spacing
// at half its multiplier; pixels move as they are.
func TestFormerBarGapsMoveToTheSpacings(t *testing.T) {
	var cfg *Config
	out := logged(t, func() {
		var err error
		if cfg, err = LoadFile(writeConfig(t, "bar:\n  module-gap: 1.5\n  button-gap: 3\n")); err != nil {
			t.Fatal(err)
		}
	})
	if cfg.Bar.GroupSpacing != Scale(1.5) || cfg.Bar.ModuleSpacing != Scale(1.5) {
		t.Errorf("group spacing %+v module spacing %+v, want 1.5 and 1.5", cfg.Bar.GroupSpacing, cfg.Bar.ModuleSpacing)
	}
	for _, want := range []string{
		"bar.module-gap moved to bar.group-spacing; rename it in the config",
		"bar.button-gap moved to bar.module-spacing; rename it in the config",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log misses %q:\n%s", want, out)
		}
	}
	cfg, err := LoadFile(writeConfig(t, "bar:\n  button-gap: 6px\n"))
	if err != nil || cfg.Bar.ModuleSpacing != Px(6) {
		t.Errorf("button-gap 6px moved as %+v: %v, want 6px", cfg.Bar.ModuleSpacing, err)
	}
}

// Where both former module gaps are set, the gap between a group's
// modules is kept and the button gap warns that it is ignored; a spacing
// set in the new shape beats both.
func TestFormerBarGapsYieldToWhatIsSet(t *testing.T) {
	var cfg *Config
	out := logged(t, func() {
		var err error
		if cfg, err = LoadFile(writeConfig(t, "bar:\n  button-group-module-gap: 7px\n  button-gap: 2\n  group-spacing: 3px\n  module-gap: 9px\n")); err != nil {
			t.Fatal(err)
		}
	})
	if cfg.Bar.ModuleSpacing != Px(7) || cfg.Bar.GroupSpacing != Px(3) {
		t.Errorf("module spacing %+v group spacing %+v, want 7px and 3px", cfg.Bar.ModuleSpacing, cfg.Bar.GroupSpacing)
	}
	for _, want := range []string{
		"bar.button-group-module-gap moved to bar.module-spacing",
		"bar.button-gap is ignored: bar.module-spacing is set",
		"bar.module-gap is ignored: bar.group-spacing is set",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log misses %q:\n%s", want, out)
		}
	}
	if out := logged(t, func() { _, _ = LoadFile(writeConfig(t, "bar:\n  module-spacing: 2px\n  group-spacing: 4px\n")) }); out != "" {
		t.Errorf("the new shape warned: %s", out)
	}
}

// The move copies: the parsed tree it was handed is left as it was.
func TestMoveKeysLeavesItsInputAlone(t *testing.T) {
	bar := map[string]any{"module-gap": 1.0}
	tree := map[string]any{"bar": bar}
	got := moveKeys(tree, "bar", barSpacingMoves)
	if _, ok := bar["module-gap"]; !ok || len(bar) != 1 {
		t.Errorf("the input changed: %v", tree)
	}
	if !hasPath(got, "bar.group-spacing") || hasPath(got, "bar.module-gap") {
		t.Errorf("moved = %v", got)
	}
	if untouched := map[string]any{"bar": map[string]any{"padding": 1.0}}; !sameTree(moveKeys(untouched, "bar", barSpacingMoves), untouched) {
		t.Error("a tree without the old keys was copied")
	}
}

// sameTree reports whether a and b are the one map.
func sameTree(a, b any) bool {
	return reflect.ValueOf(a).UnsafePointer() == reflect.ValueOf(b).UnsafePointer()
}

// The sections whose label-show moves are exactly the status modules',
// under each key they load from, and no list of modules is among them.
func TestLabelModeSectionsAreTheStatusModules(t *testing.T) {
	got := labelModeSections()
	for _, want := range []string{"modules.audio", "modules.battery", "modules.bluetooth", "modules.brightness", "modules.network", "modules.notification"} {
		if !slices.Contains(got, want) {
			t.Errorf("%v misses %s", got, want)
		}
	}
	for _, not := range []string{"modules.clock", "modules.custom", "modules.screenshot"} {
		if slices.Contains(got, not) {
			t.Errorf("%v holds %s, which keeps its label-show", got, not)
		}
	}
}
