package config

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// refusedOverrides are contents of runtime.yaml with one thing the config
// does not take, and overrides before and after it.
var refusedOverrides = map[string]struct {
	yaml string
	// path is where the refused value is, and field where in it.
	path, field string
	// set is a leaf that replaces the refused value once it is set to value,
	// empty where nothing can but a reset.
	set   string
	value any
	kind  DiagnosticKind
}{
	"a value":            {"bar:\n  location: left\n  layer: beside\n" + iconYAML, "bar.layer", "bar.layer", "bar.layer", "overlay", DiagnosticError},
	"a list":             {"bar:\n  location: left\n  layer:\n    - top\n    - bottom\n" + iconYAML, "bar.layer", "bar.layer", "bar.layer", "overlay", DiagnosticError},
	"an unknown key":     {"bar:\n  location: left\n  shape:\n    corners: 4\n" + iconYAML, "bar.shape", "bar.shape", "", nil, DiagnosticWarning},
	"an unknown section": {"bar:\n  location: left\nmodules:\n  dashboard:\n    icon-override: star\n  teapot:\n    brew: true\n", "modules.teapot", "modules.teapot", "", nil, DiagnosticWarning},
	"a struct's unknown key": {
		"animations:\n  osd:\n    enter: fade\n    wobble: 3\nbar:\n  location: left\n" + iconYAML,
		"animations.osd", "animations.osd.wobble", "animations.osd",
		map[string]any{"enter": "zoom"},
		DiagnosticError,
	},
	"no section": {"bar:\n  location: left\nosd: loud\n" + iconYAML, "osd", "osd", "osd.enabled", false, DiagnosticError},
	"a removed key": {
		"bar:\n  location: left\nmodules:\n  dashboard:\n    icon-override: star\n  systray:\n    border-show: true\n",
		"modules.systray.border-show", "modules.systray.border-show", "", nil, DiagnosticError,
	},
}

func parsedFile(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := parseYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func valueText(t *testing.T, tree any, path string) string {
	t.Helper()
	v, ok := PathValue(tree, path)
	if !ok {
		return "nothing"
	}
	return debugValue(v)
}

func TestARefusedRuntimeValueIsReportedAndLeavesTheOthersInEffect(t *testing.T) {
	for name, tc := range refusedOverrides {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "runtime.yaml", tc.yaml)
			sink, diags := collectDiags()
			cfg := Load(dir, sink).Config()
			if cfg.Bar.Location != LocationLeft || cfg.Dashboard.IconOverride != "star" {
				t.Errorf("location %v and icon %q, want both other overrides in effect", cfg.Bar.Location, cfg.Dashboard.IconOverride)
			}
			if d := diags(); len(d) != 1 || d[0].Kind != tc.kind || d[0].Field("Field") != tc.field {
				t.Errorf("diagnostics %+v, want one at %s", d, tc.field)
			}
		})
	}
}

func TestASaveKeepsWhatWasRefusedUntilItIsSetOrReset(t *testing.T) {
	for name, tc := range refusedOverrides {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "runtime.yaml", tc.yaml)
			written := valueText(t, parsedFile(t, path), tc.path)
			kept := func(after string) {
				t.Helper()
				tree := parsedFile(t, path)
				if got := valueText(t, tree, tc.path); got != written {
					t.Errorf("after %s the file holds %s at %s, want %s", after, got, tc.path, written)
				}
				if got := valueText(t, tree, iconPath); got != debugValue("star") {
					t.Errorf("after %s the file holds the icon %s, want star", after, got)
				}
			}
			svc := Load(dir, DiscardDiagnostics)
			if err := svc.Override("bar.location", "right"); err != nil {
				t.Fatal(err)
			}
			kept("another override")
			if cleared, err := Load(dir, DiscardDiagnostics).DropOverride("bar.location"); err != nil || !cleared {
				t.Fatalf("cleared %v, %v", cleared, err)
			}
			kept("a reset of another")
			if err := Load(dir, DiscardDiagnostics).SetByPath(tc.path, struct{}{}); err == nil {
				t.Error("a refused change was made")
			}
			kept("a refused change")

			if tc.set != "" {
				if err := svc.Override(tc.set, tc.value); err != nil {
					t.Fatal(err)
				}
				again := Load(dir, func(d Diagnostic) { t.Errorf("once it is set the file has %v", d) })
				if want, _ := svc.GetByPath(tc.set); valueText(t, again.Value(), tc.set) != debugValue(toPlain(want)) {
					t.Errorf("the set value is not in effect: %v", valueText(t, again.Value(), tc.set))
				}
				writeFile(t, dir, "runtime.yaml", tc.yaml)
			}
			if cleared, err := svc.DropOverride(tc.path); err != nil || !cleared {
				t.Fatalf("reset of the refused value: cleared %v, %v", cleared, err)
			}
			if got := valueText(t, parsedFile(t, path), tc.path); got != "nothing" {
				t.Errorf("after its reset the file still holds %s", got)
			}
			if cleared, _ := svc.DropOverride(tc.path); cleared {
				t.Error("a second reset found it again")
			}
		})
	}
}

func TestDroppingTheLastRefusedValueRemovesTheFile(t *testing.T) {
	for name, drop := range map[string]func(*Service) error{
		"reset":     func(s *Service) error { _, err := s.DropOverride("bar.layer"); return err },
		"reset all": (*Service).ResetAllRuntime,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "runtime.yaml", "bar:\n  layer: beside\n")
			if err := drop(Load(dir, DiscardDiagnostics)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the file stays: %v", err)
			}
		})
	}
}

func TestWhatAnotherProgramWroteIsKeptWhenItIsRefused(t *testing.T) {
	const newer = "bar:\n  location: left\n  layer: beside\n"
	for _, tc := range []struct {
		name   string
		change func(*Service) error
		want   string
	}{
		{"a change of another key", func(s *Service) error { return s.SetByPath(iconPath, "star") }, newer + iconYAML},
		{"a change of the key", func(s *Service) error { return s.SetByPath("bar.layer", "overlay") }, "bar:\n  location: left\n  layer: overlay\n"},
		{"every override dropped", (*Service).ResetAll, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			svc := Load(dir, DiscardDiagnostics)
			if err := tc.change(svc); err != nil {
				t.Fatal(err)
			}
			path := writeFile(t, dir, "runtime.yaml", newer)
			if err := svc.Save(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil && (tc.want != "" || !errors.Is(err, fs.ErrNotExist)) {
				t.Fatal(err)
			}
			if string(data) != tc.want {
				t.Errorf("the file holds\n%s, want\n%s", data, tc.want)
			}
		})
	}
}

func TestAReloadThatCannotReadTheOverridesKeepsTheRefusedOnes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n  layer: beside\n")
	svc := Load(dir, DiscardDiagnostics)
	before, _ := svc.RuntimeYAML()
	writeFile(t, dir, "runtime.yaml", "bar: [unclosed\n")
	if err := svc.reloadMain(); err == nil {
		t.Error("the reload does not say that the file is broken")
	}
	if got, _ := svc.RuntimeYAML(); got != before || !strings.Contains(got, "beside") {
		t.Errorf("the overrides are\n%s, want\n%s", got, before)
	}
}

func TestFieldsOfAValueStructSavedByTwoServicesAreBothKept(t *testing.T) {
	const saved = "animations:\n  osd:\n    enter: zoom\n    exit: zoom\n"
	set := func(path string, value any) func(*Service) error {
		return func(s *Service) error { return s.SetByPath(path, value) }
	}
	reset := func(path string) func(*Service) error {
		return func(s *Service) error { _, err := s.ResetByPath(path); return err }
	}
	const enter, exit = "animations.osd.enter", "animations.osd.exit"
	for _, tc := range []struct {
		name, config string
		first        func(*Service) error
		second       []func(*Service) error
		want         string
	}{
		{"both set", "", set(exit, "fade"), []func(*Service) error{set(enter, "fade")}, "animations:\n  osd:\n    enter: fade\n    exit: fade\n"},
		{"one unset", "", set(exit, "fade"), []func(*Service) error{set(enter, nil)}, "animations:\n  osd:\n    exit: fade\n"},
		{"one reset to the default", "", set(exit, "fade"), []func(*Service) error{reset(enter)}, "animations:\n  osd:\n    exit: fade\n"},
		{"one reset to the config file's", "animations:\n  osd:\n    enter: slide-up\n", set(exit, "fade"), []func(*Service) error{reset(enter)}, "animations:\n  osd:\n    enter: slide-up\n    exit: fade\n"},
		{"the struct dropped, then one set", "", reset("animations.osd"), []func(*Service) error{set(enter, "fade")}, "animations:\n  osd:\n    enter: fade\n"},
		{"the struct dropped, then one reset", "", reset("animations.osd"), []func(*Service) error{reset(enter)}, ""},
		{"the struct set, then one field", "", set(exit, "fade"), []func(*Service) error{set("animations.osd", map[string]any{"exit": "slide-up"}), set(enter, "fade")}, "animations:\n  osd:\n    enter: fade\n    exit: slide-up\n"},
		{"one field, then the struct", "", set(exit, "fade"), []func(*Service) error{set(enter, "fade"), set("animations.osd", map[string]any{"exit": "slide-up"})}, "animations:\n  osd:\n    exit: slide-up\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "config.yaml", tc.config)
			path := writeFile(t, dir, "runtime.yaml", saved)
			one, other := Load(dir, DiscardDiagnostics), Load(dir, DiscardDiagnostics)
			if err := errors.Join(tc.first(one), one.Save()); err != nil {
				t.Fatal(err)
			}
			for _, change := range tc.second {
				if err := change(other); err != nil {
					t.Fatal(err)
				}
			}
			if err := other.Save(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil && (tc.want != "" || !errors.Is(err, fs.ErrNotExist)) {
				t.Fatal(err)
			}
			if string(data) != tc.want {
				t.Errorf("the file holds\n%s, want\n%s", data, tc.want)
			}
			if got, _ := Load(dir, DiscardDiagnostics).GetByPath("animations.osd"); debugValue(toPlain(got)) != debugValue(plainAt(other.Config(), "animations.osd")) {
				t.Errorf("the file gives %v, the service that saved has %v", got, other.Config().Animations.Osd)
			}
		})
	}
}

func TestAFieldOfAValueStructChangesAlone(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "animations:\n  osd:\n    enter: zoom\n    exit: slide-up\n")
	svc := Load(dir, DiscardDiagnostics)
	if cleared, err := svc.ResetByPath("animations.osd.enter"); cleared || err != nil {
		t.Errorf("a reset without an override: cleared %v, %v", cleared, err)
	}
	if err := svc.SetByPath("animations.osd.enter", "fade"); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Animations.Osd; *got.Enter != AnimationFade || *got.Exit != AnimationSlideUp {
		t.Errorf("enter %v and exit %v, want fade and the config file's slide-up", got.Enter, got.Exit)
	}
	if err := svc.SetByPath("animations.osd.enter", "teleport"); err == nil {
		t.Error("an unknown animation was taken")
	}
	if cleared, err := svc.ResetByPath("animations.osd.enter"); !cleared || err != nil {
		t.Errorf("the reset: cleared %v, %v", cleared, err)
	}
	if got := svc.Config().Animations.Osd; *got.Enter != AnimationZoom || *got.Exit != AnimationSlideUp {
		t.Errorf("after the reset enter %v and exit %v, want the config file's", got.Enter, got.Exit)
	}
	if _, err := svc.ResetByPath("animations.osd.wobble"); err == nil {
		t.Error("a field the struct has not was reset")
	}
}

func TestRefusedValuesStayInTheirOrder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "runtime.yaml", "teapot: 1\nkettle: 2\nbar:\n  spout: 3\n  handle: 4\n")
	var written []string
	for range 3 {
		svc := Load(dir, DiscardDiagnostics)
		if err := svc.Override("bar.location", "left"); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(svc.RuntimePath())
		if err != nil {
			t.Fatal(err)
		}
		written = append(written, string(data))
	}
	if len(slices.Compact(written)) != 1 || !strings.Contains(written[0], "teapot: 1") {
		t.Errorf("the same overrides were written as %q", written)
	}
}
