package config

import (
	"errors"
	"maps"
	"strings"
	"testing"
)

// The tray's and the visualizer's container keys are refused with the
// reason they went, and the rest of each section still applies; the
// sections without them load clean.
func TestTheRemovedContainerKeysAreRefusedAndTheSectionsStillApply(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", `modules:
  systray:
    internal-padding: 3px
    border-show: true
    border-color: red
    button-bg-color: blue
    item-gap: 5px
  cava:
    border-show: true
    border-color: red
    button-bg-color: blue
    bars: 12
`))
	got := map[string]string{}
	for _, e := range unwrapJoined(err) {
		d, ok := errors.AsType[Diagnostic](e)
		if !ok || d.Title != "removed config key" || d.Kind != DiagnosticError || !strings.HasPrefix(d.Hint, "delete "+d.Field("Field")) {
			t.Errorf("diagnostic %v", e)
			continue
		}
		got[d.Field("Field")] = d.Field("Reason")
	}
	want := map[string]string{
		"modules.systray.internal-padding": trayIsBarButtons,
		"modules.systray.border-show":      trayIsBarButtons,
		"modules.systray.border-color":     trayIsBarButtons,
		"modules.systray.button-bg-color":  trayIsBarButtons,
		"modules.cava.border-show":         cavaDrawsNoContainer,
		"modules.cava.border-color":        cavaDrawsNoContainer,
		"modules.cava.button-bg-color":     cavaDrawsNoContainer,
	}
	if !maps.Equal(got, want) {
		t.Errorf("removed keys = %v, want %v", got, want)
	}
	if cfg.Systray.ItemGap != Px(5) || cfg.Cava.Bars != 12 {
		t.Errorf("the sections' other keys did not apply: systray %+v, cava bars %v", cfg.Systray, cfg.Cava.Bars)
	}
	if _, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  systray:\n    item-gap: 5px\n  cava:\n    bars: 12\n    internal-padding: 3px\n")); err != nil {
		t.Errorf("systray and cava sections without removed keys = %v", err)
	}
}

func TestTrayPatternsAreCaseSensitiveGlobsOverIDAndTitle(t *testing.T) {
	const id, title = "com.discord.Discord", "Discord"
	for _, c := range []struct {
		pattern string
		hidden  bool
	}{
		{"*discord*", true},
		{"Discord", true},
		{"*DISCORD*", false},
		{"slack", false},
	} {
		cfg := SystrayConfig{Blacklist: []string{c.pattern}}
		if got := cfg.Hidden(id, title); got != c.hidden {
			t.Errorf("%q hides %v, want %v", c.pattern, got, c.hidden)
		}
	}
	icon := "x"
	cfg := SystrayConfig{Overrides: []TrayItemOverride{{Name: "nope"}, {Name: "*Discord", Icon: &icon}, {Name: "Discord"}}}
	o, ok := cfg.Override(id, title)
	if !ok || o.Name != "*Discord" {
		t.Errorf("override %+v, %v; want the first match", o, ok)
	}
	if _, ok := cfg.Override("org.slack", "Slack"); ok {
		t.Error("an item no override names has one")
	}
}
