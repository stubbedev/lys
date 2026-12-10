package config

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func diagnosticsTitled(err error, title string) []Diagnostic {
	var out []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == title {
			out = append(out, d)
		}
	}
	return out
}

func TestAudioSectionLoads(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, `modules:
  audio:
    speaker-icons: [a, b]
    speaker-icon-muted: s-off
    format: "Vol {{ percent }}"
    scroll-up: lys-shell audio output-volume +2
    dropdown-app-icons: native
`))
	if err != nil {
		t.Fatalf("a valid audio section: %v", err)
	}
	a := cfg.Audio
	if !slices.Equal(a.SpeakerIcons, []string{"a", "b"}) || a.SpeakerIconMuted != "s-off" || a.Format != "Vol {{ percent }}" ||
		a.DropdownAppIcons != AppIconSourceNative {
		t.Errorf("audio = %+v", a)
	}
	if a.ScrollUp.Kind != ClickShell || a.ScrollUp.Command != "lys-shell audio output-volume +2" {
		t.Errorf("scroll-up = %+v, want the output-volume command", a.ScrollUp)
	}
	if a.ScrollDown != DefaultsAudio().ScrollDown {
		t.Errorf("an unset scroll-down = %+v, want the default", a.ScrollDown)
	}
	if cfg.Microphone != DefaultsMicrophone() {
		t.Errorf("the audio section moved the microphone: %+v", cfg.Microphone)
	}
}

func TestMicrophoneSectionLoads(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, `modules:
  microphone:
    icon-live: m-on
    icon-muted: m-off
    hide-when-idle: true
    capture-camera-icon: cam
    capture-screen-icon: scr
    capture-color: status-error
    format: "Mic {{ percent }}"
    scroll-up: lys-shell audio input-volume +2
`))
	if err != nil {
		t.Fatalf("a valid microphone section: %v", err)
	}
	m := cfg.Microphone
	if m.IconLive != "m-on" || m.IconMuted != "m-off" || !m.HideWhenIdle || m.CaptureCameraIcon != "cam" || m.CaptureScreenIcon != "scr" ||
		m.CaptureColor != mustColor("status-error") || m.Format != "Mic {{ percent }}" {
		t.Errorf("microphone = %+v", m)
	}
	if m.ScrollUp.Kind != ClickShell || m.ScrollUp.Command != "lys-shell audio input-volume +2" {
		t.Errorf("scroll-up = %+v, want the input-volume command", m.ScrollUp)
	}
	if m.ScrollDown != DefaultsMicrophone().ScrollDown {
		t.Errorf("an unset scroll-down = %+v, want the default", m.ScrollDown)
	}
}

func TestAudioDefaultsTargetTheSpeakerAndMicrophoneDefaultsTheMicrophone(t *testing.T) {
	a, m := DefaultsAudio(), DefaultsMicrophone()
	for name, tc := range map[string]struct {
		got  ClickAction
		want string
	}{
		"audio left-click":        {a.LeftClick, "dropdown:audio"},
		"audio middle-click":      {a.MiddleClick, "lys-shell audio output-mute"},
		"audio scroll-up":         {a.ScrollUp, "lys-shell audio output-volume +5"},
		"audio scroll-down":       {a.ScrollDown, "lys-shell audio output-volume -5"},
		"audio right-click":       {a.RightClick, ""},
		"microphone left-click":   {m.LeftClick, "dropdown:audio"},
		"microphone middle-click": {m.MiddleClick, "lys-shell audio input-mute"},
		"microphone scroll-up":    {m.ScrollUp, "lys-shell audio input-volume +5"},
		"microphone scroll-down":  {m.ScrollDown, "lys-shell audio input-volume -5"},
		"microphone right-click":  {m.RightClick, ""},
	} {
		if tc.got.String() != tc.want {
			t.Errorf("%s = %q, want %q", name, tc.got.String(), tc.want)
		}
	}
	if m.Format != "{{ percent }}%" || m.Label != LabelHover || m.HideWhenIdle {
		t.Errorf("microphone defaults %+v, want its percent on hover, shown while idle", m)
	}
}

func TestTheDefaultLayoutPutsTheMicrophoneRightAfterTheSpeaker(t *testing.T) {
	right := DefaultBarLayout().Right
	group := slices.IndexFunc(right, func(item BarItem) bool { return item.IsGroup() && item.Group.Name == StatusGroupName })
	if group < 0 {
		t.Fatalf("the default layout's right section %+v holds no status group", right)
	}
	members := right[group].Group.Modules
	at := slices.Index(members, BarItem{Module: ModuleAudio})
	if at < 0 || at+1 >= len(members) || members[at+1] != (BarItem{Module: ModuleMicrophone}) {
		t.Errorf("the default status group %+v, want microphone right after audio", members)
	}
}

func TestInvalidAudioAndMicrophoneValuesAreErrors(t *testing.T) {
	for _, tc := range []struct{ section, body, field, kept string }{
		{"audio", "dropdown-app-icons: theme", "modules.audio.dropdown-app-icons", "speaker-icon-muted"},
		{"audio", "speaker-icons: ld-volume-symbolic", "modules.audio.speaker-icons", "speaker-icon-muted"},
		{"microphone", "capture-color: not-a-color", "modules.microphone.capture-color", "icon-live"},
		{"microphone", "hide-when-idle: sometimes", "modules.microphone.hide-when-idle", "icon-live"},
	} {
		cfg, err := LoadFile(writeConfig(t, "modules:\n  "+tc.section+":\n    "+tc.body+"\n    "+tc.kept+": kept\n"))
		diags := diagnosticsTitled(err, "invalid config value")
		if len(diags) != 1 || diags[0].Field("Field") != tc.field {
			t.Errorf("%q: diagnostics %+v from %v, want one for %s", tc.body, diags, err, tc.field)
			continue
		}
		if kept := map[string]string{"audio": cfg.Audio.SpeakerIconMuted, "microphone": cfg.Microphone.IconLive}[tc.section]; kept != "kept" {
			t.Errorf("%q: the section's valid keys did not apply: %s %q", tc.body, tc.kept, kept)
		}
	}
}

// The microphone and the capture indicator left the audio module: each
// key they took is an error that names where it lives now, and the
// audio section's other keys still apply.
func TestTheAudioSectionsMicrophoneKeysPointToTheMicrophone(t *testing.T) {
	moved := map[string]string{
		"mic-icon":            "modules.microphone.icon-live",
		"mic-icon-muted":      "modules.microphone.icon-muted",
		"mic-hide-when-idle":  "modules.microphone.hide-when-idle",
		"capture-camera-icon": "modules.microphone.capture-camera-icon",
		"capture-screen-icon": "modules.microphone.capture-screen-icon",
		"capture-color":       "modules.microphone.capture-color",
	}
	var body strings.Builder
	body.WriteString("modules:\n  audio:\n    speaker-icon-muted: kept\n")
	for _, key := range slices.Sorted(maps.Keys(moved)) {
		value := "x"
		if key == "mic-hide-when-idle" {
			value = "true"
		}
		body.WriteString("    " + key + ": " + value + "\n")
	}
	cfg, err := LoadFile(writeConfig(t, body.String()))
	diags := diagnosticsTitled(err, "removed config key")
	if len(diags) != len(moved) {
		t.Fatalf("diagnostics %+v from %v, want one per moved key", diags, err)
	}
	for _, d := range diags {
		key := strings.TrimPrefix(d.Field("Field"), "modules.audio.")
		if d.Kind != DiagnosticError || d.Hint != moved[key] || !strings.Contains(d.Field("Reason"), "microphone module") {
			t.Errorf("diagnostic %+v, want an error pointing %s to %s", d, key, moved[key])
		}
	}
	if cfg.Audio.SpeakerIconMuted != "kept" || cfg.Microphone != DefaultsMicrophone() {
		t.Errorf("audio %+v, microphone %+v: want the audio key applied and the microphone untouched", cfg.Audio, cfg.Microphone)
	}
	if _, err := LoadFile(writeConfig(t, "modules:\n  audio:\n    speaker-icon-muted: kept\n  microphone:\n    icon-live: kept\n")); err != nil {
		t.Errorf("audio and microphone sections with their own keys = %v", err)
	}
}

func TestRemovedModulesInALayoutNameTheirReplacement(t *testing.T) {
	for name, replacement := range map[string]BarModule{"volume": ModuleAudio, "privacy": ModuleMicrophone, "screen-share": ModuleMicrophone} {
		want := "bar module `" + name + "` was removed; use `" + string(replacement) + "`"
		for shape, left := range map[string]string{
			"plain":   name,
			"classed": "{module: " + name + ", class: x}",
			"grouped": "{name: g, modules: [clock, " + name + "]}",
		} {
			cfg, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - left: [clock, "+left+"]\n"))
			diags := diagnosticsTitled(err, "invalid config value")
			if len(diags) != 1 || diags[0].Field("Error") != want {
				t.Errorf("%s %s: diagnostics %+v from %v, want %q", shape, name, diags, err, want)
			}
			if len(cfg.Bar.Layout) != 1 || !reflect.DeepEqual(cfg.Bar.Layout[0].Right, DefaultBarLayout().Right) {
				t.Errorf("%s %s: a refused layout = %+v, want the default", shape, name, cfg.Bar.Layout)
			}
		}
	}
	var module BarModule
	err := module.UnmarshalConfig("volume")
	if removed, ok := errors.AsType[*RemovedModuleError](err); !ok || removed.Module != "volume" || removed.Replacement != ModuleAudio {
		t.Errorf("volume = %v, want a RemovedModuleError naming audio", err)
	}
	if err := module.UnmarshalConfig("microphone"); err != nil || module != ModuleMicrophone {
		t.Errorf("microphone = %q %v, want the microphone module", module, err)
	}
}

func TestOtherLayoutErrorsAreNotRemovedModules(t *testing.T) {
	for _, left := range []string{"nope", "{module: clock}", "{name: g, modules: [nope]}"} {
		_, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - left: ["+left+"]\n"))
		if err == nil || strings.Contains(err.Error(), "was removed") || !strings.Contains(err.Error(), "untagged enum BarItem") {
			t.Errorf("%s: %v, want the untagged-enum error", left, err)
		}
	}
	cfg, err := LoadFile(writeConfig(t, "bar:\n  layout:\n    - left: [audio, {module: audio, class: x}, microphone, {name: g, modules: [microphone]}]\n"))
	if err != nil {
		t.Fatalf("audio and microphone in a layout: %v", err)
	}
	if left := cfg.Bar.Layout[0].Left; len(left) != 4 || left[2] != (BarItem{Module: ModuleMicrophone}) || left[3].Group.Modules[0].Module != ModuleMicrophone {
		t.Errorf("layout left = %+v, want the microphone where it was named", left)
	}
}

func TestRemovedModuleSectionsNameTheirReplacement(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, `modules:
  volume:
    format: "{{ percent }}"
  privacy: {}
  screen-share: {}
  microphone:
    icon-live: kept
`))
	diags := diagnosticsTitled(err, "removed config key")
	var fields []string
	for _, d := range diags {
		fields = append(fields, d.Field("Field"))
		name := strings.TrimPrefix(d.Field("Field"), "modules.")
		replacement := map[string]string{"volume": "audio", "privacy": "microphone", "screen-share": "microphone"}[name]
		if d.Kind != DiagnosticError || d.Hint != "modules."+replacement || d.Field("Reason") != "bar module `"+name+"` was removed; use `"+replacement+"`" {
			t.Errorf("diagnostic %+v", d)
		}
	}
	if want := []string{"modules.privacy", "modules.screen-share", "modules.volume"}; !slices.Equal(fields, want) {
		t.Errorf("removed sections %v from %v, want %v", fields, err, want)
	}
	if cfg.Microphone.IconLive != "kept" {
		t.Errorf("the microphone section did not apply beside the removed ones: %q", cfg.Microphone.IconLive)
	}
}
