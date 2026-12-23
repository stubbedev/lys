package config

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/formercommand"
)

func formerCommands(diags []Diagnostic) []Diagnostic {
	return slices.DeleteFunc(slices.Clone(diags), func(d Diagnostic) bool { return d.Title != "former command" })
}

// Every line lys wrote reads as what took over, and does in the shell what
// it did there; the runtime file, which lys writes, has the new line from its
// next change on.
func TestACommandLysWroteIsReadAsWhatTookOver(t *testing.T) {
	for _, c := range formercommand.Commands {
		for _, arguments := range c.Rewritten {
			former := strings.TrimSpace(c.Former + " " + arguments)
			dir := t.TempDir()
			writeFile(t, dir, "runtime.yaml", "modules:\n  audio:\n    left-click: "+former+"\n")
			var diags []Diagnostic
			svc := Load(dir, func(d Diagnostic) { diags = append(diags, d) })
			if got := svc.Config().Audio.LeftClick.String(); got != c.With(arguments) || len(diags) != 0 {
				t.Errorf("%q is read as %q with %+v, want %q", former, got, diags, c.With(arguments))
			}
			if err := svc.Override("bar.location", "left"); err != nil {
				t.Fatal(err)
			}
			if saved, err := os.ReadFile(filepath.Join(dir, "runtime.yaml")); err != nil || !strings.Contains(string(saved), "left-click: "+c.With(arguments)+"\n") {
				t.Errorf("%q is saved as %s %v", former, saved, err)
			}
		}
	}
}

func TestTheShellStillRunsItsOwnActionsUnderTheFormerNames(t *testing.T) {
	for line, want := range map[string]ClickAction{
		"lys-shell idle toggle":              {Kind: ClickShellBuiltin, Builtin: ShellBuiltinIdleToggle},
		"lys-shell idle toggle --indefinite": {Kind: ClickShellBuiltin, Builtin: ShellBuiltinIdleToggleIndefinite},
		"lys-shell notify dnd":               {Kind: ClickShellBuiltin, Builtin: ShellBuiltinDndToggle},
		"lys-shell recorder toggle":          {Kind: ClickShellBuiltin, Builtin: ShellBuiltinRecorderToggle},
		"lys-shell recorder start":           {Kind: ClickShellBuiltin, Builtin: ShellBuiltinRecorderStart},
		"lys-shell recorder stop":            {Kind: ClickShellBuiltin, Builtin: ShellBuiltinRecorderStop},
		"lys-shell recorder pause":           {Kind: ClickShellBuiltin, Builtin: ShellBuiltinRecorderPause},
		"lys-shell recorder resume":          {Kind: ClickShellBuiltin, Builtin: ShellBuiltinRecorderResume},
		"lys-shell focus end":                {Kind: ClickShellBuiltin, Builtin: ShellBuiltinFocusEnd},
		"lys-shell screenshot":               {Kind: ClickScreenshot, Screenshot: ScreenshotBinding{Mode: ScreenshotRegion}},
		"lys-shell screenshot output":        {Kind: ClickScreenshot, Screenshot: ScreenshotBinding{Mode: ScreenshotOutput}},
		"lys-shell screenshot qr":            {Kind: ClickScreenRead, Reading: ScreenReadQR},
		"lys-shell audio output-mute":        {Kind: ClickShell, Command: SpeakerMuteCommand},
		"lys-shell audio output-volume +5":   {Kind: ClickShell, Command: SpeakerVolumeUpCommand},
		"lys-shell audio output-volume -5":   {Kind: ClickShell, Command: SpeakerVolumeDownCommand},
		"lys-shell audio input-mute":         {Kind: ClickShell, Command: MicMuteCommand},
		"lys-shell audio input-volume +5":    {Kind: ClickShell, Command: MicVolumeUpCommand},
		"lys-shell audio input-volume -5":    {Kind: ClickShell, Command: MicVolumeDownCommand},
	} {
		cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  clock:\n    left-click: "+line+"\n"))
		if cfg.Clock.LeftClick != want {
			t.Errorf("%q = %+v, want %+v", line, cfg.Clock.LeftClick, want)
		}
		if d := asDiagnostics(err); len(d) != 1 || d[0].Kind != DiagnosticWarning || d[0].Field("Field") != "modules.clock.left-click" || d[0].Field("Value") != line {
			t.Errorf("%q in the config file is reported as %v", line, err)
		}
	}
}

func asDiagnostics(err error) []Diagnostic {
	var out []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := e.(Diagnostic); ok { //nolint:errorlint // the joined errors of LoadFile are its diagnostics
			out = append(out, d)
		}
	}
	return out
}

// A person's own line stays what it is, wherever a config takes a command,
// and is an error that names what to write.
func TestAPersonsFormerCommandIsReportedAndLeftAlone(t *testing.T) {
	const yaml = `modules:
  audio:
    scroll-up: lys-shell audio output-volume +3
  workspaces:
    middle-click: lys-shell media next spotify
  power:
    lock-command: lys-shell lock
  custom:
    - id: gpu
      command: gpu-usage | tee /tmp/gpu
      left-click: sleep 1; lys-shell notify dnd --until 30m
      on-action: lys-shell power status
launcher:
  run:
    run-command: lys-shell recorder replay save && {cmd}
`
	want := [][3]string{
		{"launcher.run.run-command", "lys-shell recorder replay save && {cmd}", "`lys-shell recorder replay save` is now `lysctl capture save-replay`"},
		{"modules.audio.scroll-up", "lys-shell audio output-volume +3", "`lys-shell audio output-volume` is now `lysctl audio volume`"},
		{"modules.custom[0].left-click", "sleep 1; lys-shell notify dnd --until 30m", "`lys-shell notify dnd --until` is now `lysctl notification dnd --until`"},
		{"modules.custom[0].on-action", "lys-shell power status", "`lys-shell power status` is now `lysctl power profile`"},
		{"modules.power.lock-command", "lys-shell lock", "`lys-shell lock` is now `lysctl session lock`"},
		{"modules.workspaces.middle-click", "lys-shell media next spotify", "`lys-shell media next` is now `lysctl media next`"},
	}
	for _, file := range []string{"config.yaml", "runtime.yaml"} {
		dir := t.TempDir()
		writeFile(t, dir, file, yaml)
		var diags []Diagnostic
		cfg := Load(dir, func(d Diagnostic) { diags = append(diags, d) }).Config()
		var got [][3]string
		for _, d := range formerCommands(diags) {
			if d.Kind != DiagnosticError {
				t.Errorf("%s: %+v is no error", file, d)
			}
			got = append(got, [3]string{d.Field("Field"), d.Field("Value"), d.Hint})
		}
		slices.SortFunc(got, func(a, b [3]string) int { return strings.Compare(a[0], b[0]) })
		if !slices.Equal(got, want) || len(diags) != len(want) {
			t.Errorf("%s: reported %q, want %q", file, diags, want)
		}
		lines := maps.Collect(Commands(cfg))
		for _, w := range want {
			if lines[w[0]] != w[1] {
				t.Errorf("%s: %s is %q, want %q", file, w[0], lines[w[0]], w[1])
			}
		}
	}
}

func TestTheDefaultsNameNoFormerCommand(t *testing.T) {
	seen := 0
	for path, line := range Commands(Defaults()) {
		seen++
		if c, former := formercommand.Find(line); former {
			t.Errorf("%s is %q: %s", path, line, c)
		}
	}
	if seen == 0 {
		t.Error("the defaults have no command")
	}
}

// The walk passes over maps, whose values it could not write back.
func TestNoMapOfTheConfigHoldsACommand(t *testing.T) {
	var walk func(t reflect.Type, in string, inMap bool, seen map[reflect.Type]bool) []string
	walk = func(typ reflect.Type, in string, inMap bool, seen map[reflect.Type]bool) []string {
		if typ.Implements(commandHolderType) {
			if inMap {
				return []string{in}
			}
			return nil
		}
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice:
			return walk(typ.Elem(), in, inMap, seen)
		case reflect.Map:
			return walk(typ.Elem(), in, true, seen)
		case reflect.Struct:
			if seen[typ] || typ.Implements(marshalerType) || reflect.PointerTo(typ).Implements(marshalerType) {
				return nil
			}
			seen[typ] = true
			defer delete(seen, typ)
			var found []string
			for _, f := range fieldsOf(typ) {
				if inMap && f.semantic == commandSemantic {
					found = append(found, joinPath(in, f.key))
				}
				found = append(found, walk(f.typ, joinPath(in, f.key), inMap, seen)...)
			}
			return found
		}
		return nil
	}
	if found := walk(typeOf[Config](), "", false, map[reflect.Type]bool{}); len(found) > 0 {
		t.Errorf("commands in maps: %q", found)
	}
}
