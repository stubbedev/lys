package config

import (
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/wm"
)

var noFiles = Host{ReadFile: func(path string) ([]byte, error) { return nil, fmt.Errorf("open %s: %w", path, fs.ErrNotExist) }}

func configAndRuntime(config, runtime string) []Layer {
	return []Layer{
		{Source: SourceConfig, File: "config.yaml", Data: []byte(config)},
		{Source: SourceRuntime, File: configfile.Runtime, Data: []byte(runtime)},
	}
}

func TestARuntimeOverrideWinsAndWhatItLeavesOutFallsThrough(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("gaps:\n  inner: 3\nborders:\n  width: 5\n", "gaps:\n  inner: 7\n")...)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := Parse("config.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WM.Gaps.Inner != 7 || cfg.Decor.BorderWidth != 5 || cfg.Decor.Rounding != empty.Decor.Rounding {
		t.Fatalf("gaps %d, borders %d, rounding %d; want the override's 7, the file's 5 and the built-in %d", cfg.WM.Gaps.Inner, cfg.Decor.BorderWidth, cfg.Decor.Rounding, empty.Decor.Rounding)
	}
	if cfg.WM.Gaps.Outer != empty.WM.Gaps.Outer {
		t.Fatalf("gaps.outer %v, want the built-in %v beside the overridden gaps.inner", cfg.WM.Gaps.Outer, empty.WM.Gaps.Outer)
	}
}

func TestARuntimeOverrideReplacesAListWhole(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("autostart: [a, b]\n", "autostart: [c]\n")...)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Autostart) != 1 || cfg.Autostart[0] != "c" {
		t.Fatalf("autostart %v, want [c]", cfg.Autostart)
	}
}

func TestARuntimeOverrideAppliesOverTheBuiltInConfig(t *testing.T) {
	cfg, err := ParseLayers(
		compositor.DefaultAccent,
		noFiles,
		Layer{Source: SourceBuiltIn, File: "built-in config", Data: Default},
		Layer{Source: SourceRuntime, File: configfile.Runtime, Data: []byte("gaps:\n  inner: 9\n")},
	)
	if err != nil {
		t.Fatal(err)
	}
	builtIn, err := Parse("built-in config", Default)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WM.Gaps.Inner != 9 || len(cfg.Binds) != len(builtIn.Binds) || len(cfg.Binds) == 0 {
		t.Fatalf("gaps %d and %d binds, want 9 and the built-in config's %d", cfg.WM.Gaps.Inner, len(cfg.Binds), len(builtIn.Binds))
	}
}

func TestABadOverrideNamesItsOwnFileLineAndKey(t *testing.T) {
	_, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("borders:\n  width: 2\n", "\ngaps:\n  inner: -1\n")...)
	if err == nil || !strings.Contains(err.Error(), configfile.Runtime+":3: gaps.inner: -1 is not zero or more") {
		t.Fatalf("%v", err)
	}
	_, err = ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("gaps:\n  inner: -1\n", "borders:\n  width: 2\n")...)
	if err == nil || !strings.Contains(err.Error(), "config.yaml:2: gaps.inner") {
		t.Fatalf("a bad config.yaml key below an override: %v", err)
	}
}

func TestAnOverrideThatDoesNotDecodeNamesItsOwnFileAndLine(t *testing.T) {
	_, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("gaps:\n  inner: 1\n", "\ntabs:\n  height: tall\n")...)
	if err == nil || !strings.Contains(err.Error(), configfile.Runtime+": yaml: unmarshal errors:\n  line 3: cannot unmarshal") {
		t.Fatalf("%v", err)
	}
	_, err = ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("", "gaps: [\n")...)
	if err == nil || !strings.HasPrefix(err.Error(), configfile.Runtime+": ") {
		t.Fatalf("an override that is not YAML: %v", err)
	}
}

func TestAnUnknownKeyInAnOverrideWarnsAtItsLine(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("gaps:\n  inner: 1\n", "gaps:\n  wide: 1\n")...)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 1 || !strings.HasPrefix(cfg.Warnings[0].Error(), configfile.Runtime+":2: gaps.wide: unknown key") {
		t.Fatalf("warnings %v", cfg.Warnings)
	}
}

func TestEachBindRemembersTheFileItCameFrom(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("binds:\n  - {chord: SUPER + Q, action: kill}\n", "submaps:\n  resize:\n    - {chord: SUPER + Q, action: kill}\n")...)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range cfg.Binds {
		if file, _ := cfg.where(b.Line); (b.Submap == "") != (file == "config.yaml") {
			t.Fatalf("bind %+v comes from %s", b, file)
		}
	}
}

func TestSourcesSayWhichLayerEachKeyComesFrom(t *testing.T) {
	keys, err := Sources(configAndRuntime("gaps:\n  inner: 3\n  outer: 4\ninput:\n  devices:\n    \"Mouse.v2\": {tap: true}\n", "gaps:\n  inner: 7\n")...)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]KeySource{}
	for _, k := range keys {
		got[strings.Join(k.Path, "/")] = k
	}
	want := map[string]KeySource{
		"gaps/inner":                 {Source: SourceRuntime, File: configfile.Runtime, Line: 2, Value: 7},
		"gaps/outer":                 {Source: SourceConfig, File: "config.yaml", Line: 3, Value: 4},
		"input/devices/Mouse.v2/tap": {Source: SourceConfig, File: "config.yaml", Line: 6, Value: true},
	}
	if len(got) != len(want) {
		t.Fatalf("keys %+v", keys)
	}
	for path, w := range want {
		g := got[path]
		if g.Source != w.Source || g.File != w.File || g.Line != w.Line || g.Value != w.Value {
			t.Errorf("%s: %+v, want %+v", path, g, w)
		}
	}
}

func TestOneLayerParsesAsParseDoes(t *testing.T) {
	text := []byte("gaps:\n  inner: 3\ntabs:\n  height: 0\n")
	_, one := Parse("config.yaml", text)
	_, layered := ParseLayers(compositor.DefaultAccent, noFiles, Layer{Source: SourceConfig, File: "config.yaml", Data: text})
	if one == nil || layered == nil || one.Error() != layered.Error() {
		t.Fatalf("%v, %v", one, layered)
	}
}

func TestAListItemErrorNamesTheFileAndLineOfItsItem(t *testing.T) {
	const pad = "gaps:\n  inner: 1\n"
	cases := []struct {
		name, item, want string
	}{
		{"bind without chord", "binds:\n  - action: kill\n", ":4: binds[0].chord: is missing"},
		{"bind without action", "binds:\n  - chord: SUPER + Q\n", ":4: binds[0].action: is missing"},
		{"bind with a bad action", "binds:\n  - chord: SUPER + Q\n    action: frobnicate\n", ":5: binds[0].action: "},
		{"submap bind without action", "submaps:\n  resize:\n    - chord: SUPER + Q\n", ":5: submaps.resize[0].action: is missing"},
		{"submap bind with a bad flag", "submaps:\n  resize:\n    - chord: SUPER + Q\n      action: kill\n      flags: [sticky]\n", ":7: submaps.resize[0].flags: unknown flag"},
		{"swipe without fingers", "gestures:\n  swipe:\n    - direction: left\n      action: kill\n", ":5: gestures.swipe[0].fingers: is missing"},
		{"swipe without direction", "gestures:\n  swipe:\n    - fingers: 3\n      action: kill\n", ":5: gestures.swipe[0].direction: is missing"},
		{"swipe with a bad direction", "gestures:\n  swipe:\n    - fingers: 3\n      direction: sideways\n      action: kill\n", ":6: gestures.swipe[0].direction: "},
		{"pinch without action or drive", "gestures:\n  pinch:\n    - fingers: 2\n      direction: in\n", ":5: gestures.pinch[0]: takes exactly one of action and drive"},
		{"pinch with too few fingers", "gestures:\n  pinch:\n    - fingers: 1\n      direction: in\n      action: kill\n", ":5: gestures.pinch[0].fingers: 1 is not a pinch"},
		{"hold without fingers", "gestures:\n  hold:\n    - action: kill\n", ":5: gestures.hold[0].fingers: is missing"},
		{"hold with a direction", "gestures:\n  hold:\n    - fingers: 1\n      direction: up\n      action: kill\n", ":6: gestures.hold[0].direction: a hold has no direction"},
		{"output without match", "outputs:\n  - scale: 2\n", ":4: outputs[0].match: is missing"},
		{"output with a bad bitdepth", "outputs:\n  - match: DP-1\n    bitdepth: 7\n", ":5: outputs[0].bitdepth: 7 is not 8 or 10"},
		{"rule without a match", "rules:\n  - float: true\n", ":4: rules[0]: matches every window"},
		{"rule with a bad size", "rules:\n  - app_id: foot\n    size: big\n", ":5: rules[0].size: \"big\" is not"},
	}
	for _, c := range cases {
		for _, file := range []string{"config.yaml", configfile.Runtime} {
			config, runtime := pad, pad
			if file == configfile.Runtime {
				runtime += c.item
			} else {
				config += c.item
			}
			_, err := ParseLayers(compositor.DefaultAccent, noFiles,
				Layer{Source: SourceBuiltIn, File: "built-in config", Data: Default},
				Layer{Source: SourceConfig, File: "config.yaml", Data: []byte(config)},
				Layer{Source: SourceRuntime, File: configfile.Runtime, Data: []byte(runtime)},
			)
			if err == nil || !strings.Contains(err.Error(), file+c.want) {
				t.Errorf("%s in %s: %v; want %s%s", c.name, file, err, file, c.want)
			}
		}
	}
}

const formerCommands = `autostart: [lys-shell logout]
binds:
  - {chord: SUPER + Print, action: exec lys-shell screenshot region}
  - {chord: SUPER + M, action: exec lys-shell media next spotify}
  - {chord: SUPER + F, action: "summon ^foot$ lys-shell idle toggle"}
submaps:
  shots: [{chord: O, action: exec lys-shell screenshot output}]
gestures:
  hold: [{fingers: 3, action: exec lys-shell recorder toggle}]
scratchpads:
  color: {exec: lys-shell colorpicker}
`

func commandsOf(cfg Config) []string {
	commands := append(cfg.Autostart, cfg.WM.Scratchpads["color"].Exec)
	for _, b := range cfg.Binds {
		commands = append(commands, b.Action.String())
	}
	for _, g := range cfg.Gestures.Binds {
		if action, ok := g.Action.(wm.ExecAction); ok {
			commands = append(commands, action.String())
		}
	}
	return commands
}

func warnings(cfg Config) []string {
	out := make([]string, len(cfg.Warnings))
	for i, w := range cfg.Warnings {
		out[i] = w.Error()
	}
	return out
}

func TestACommandLysSettingsWroteRunsWhatTookOver(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime("", formerCommands)...)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"lysctl session logout --yes", "lysctl capture color --copy", "exec lysctl capture region", "exec lys-shell media next spotify",
		"summon ^foot$ lysctl idle toggle", "exec lysctl capture output", "exec lysctl capture toggle",
	}
	if got := commandsOf(cfg); !slices.Equal(got, want) {
		t.Errorf("runs %q, want %q", got, want)
	}
	if got, want := warnings(cfg), []string{"runtime.yaml:4: binds[1].action: `lys-shell media next` is now `lysctl media next`"}; !slices.Equal(got, want) {
		t.Errorf("warned %q, want %q", got, want)
	}
}

func TestAPersonsFormerCommandIsWarnedOfAndLeftAlone(t *testing.T) {
	cfg, err := ParseLayers(compositor.DefaultAccent, noFiles, configAndRuntime(formerCommands, "")...)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"lys-shell logout", "lys-shell colorpicker", "exec lys-shell screenshot region", "exec lys-shell media next spotify",
		"summon ^foot$ lys-shell idle toggle", "exec lys-shell screenshot output", "exec lys-shell recorder toggle",
	}
	if got := commandsOf(cfg); !slices.Equal(got, want) {
		t.Errorf("runs %q, want %q", got, want)
	}
	got := warnings(cfg)
	slices.Sort(got)
	wantWarnings := []string{
		"config.yaml:11: scratchpads.color.exec: `lys-shell colorpicker` is now `lysctl capture color --copy`",
		"config.yaml:1: autostart[0]: `lys-shell logout` is now `lysctl session logout --yes`",
		"config.yaml:3: binds[0].action: `lys-shell screenshot region` is now `lysctl capture region`",
		"config.yaml:4: binds[1].action: `lys-shell media next` is now `lysctl media next`",
		"config.yaml:5: binds[2].action: `lys-shell idle toggle` is now `lysctl idle toggle`",
		"config.yaml:7: submaps.shots[0].action: `lys-shell screenshot output` is now `lysctl capture output`",
		"config.yaml:9: gestures.hold[0].action: `lys-shell recorder toggle` is now `lysctl capture toggle`",
	}
	if !slices.Equal(got, wantWarnings) {
		t.Errorf("warned %q, want %q", got, wantWarnings)
	}
}

func TestSourcesTellTheCommandsThatRun(t *testing.T) {
	for source, want := range map[string]string{SourceRuntime: "lysctl session logout --yes", SourceConfig: "lys-shell logout "} {
		keys, err := Sources(Layer{Source: source, File: "a.yaml", Data: []byte("binds: [{chord: Q, action: \"exec lys-shell logout \", description: lys-shell logout}]\n")})
		if err != nil {
			t.Fatal(err)
		}
		bind := map[string]any{"chord": "Q", "action": "exec " + want, "description": "lys-shell logout"}
		if len(keys) != 1 || !reflect.DeepEqual(keys[0].Value, []any{bind}) {
			t.Errorf("%s: %v, want %v", source, keys, bind)
		}
	}
}
